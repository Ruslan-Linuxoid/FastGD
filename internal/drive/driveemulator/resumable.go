package driveemulator

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	drive "google.golang.org/api/drive/v3"
)

type session struct {
	create bool
	id     string
	meta   *drive.File
	size   int64
	data   []byte

	sum    hash.Hash
	taking sync.Mutex

	doneID string
}

func (e *resumable) held(s *session) (n int64) {
	e.Items.locked(func() { n = int64(len(s.data)) })
	return n
}

type uploadPace struct {
	delay time.Duration
	rate  int64
}

func (e *Emulator) SetUploadPace(d time.Duration, bytesPerSecond int64) {
	e.uploadPace.Store(&uploadPace{delay: d, rate: bytesPerSecond})
}

func (e *resumable) answerLate(w http.ResponseWriter, r *http.Request, d time.Duration) {
	rec := httptest.NewRecorder()
	e.API.serve(rec, r)
	late := time.NewTimer(d)
	defer late.Stop()
	select {
	case <-late.C:
	case <-r.Context().Done():
		return
	}
	maps.Copy(w.Header(), rec.Header())
	w.WriteHeader(rec.Code)
	_, _ = w.Write(rec.Body.Bytes())
}

func (e *resumable) CutUploads(count, n int) {
	e.Items.locked(func() { e.cutChunks = cuts{count, n} })
}

func (e *resumable) ExpireUploadSessions() { e.Items.locked(func() { clear(e.sessions) }) }

func (e *Emulator) SessionBytes() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	var n int64
	for _, s := range e.sessions {
		n += int64(len(s.data))
	}
	return n
}

func (e *resumable) startSession(w http.ResponseWriter, r *http.Request, s *session) {
	size, err := strconv.ParseInt(r.Header.Get("X-Upload-Content-Length"), 10, 64)
	if err != nil || size < 0 {
		writeError(w, http.StatusBadRequest, "badRequest", "no X-Upload-Content-Length")
		return
	}
	s.size, s.sum = size, md5.New()

	if e.contentDir != "" {
		s.data = e.store.room(size)
	}
	if s.create && s.meta.MimeType == "" {
		s.meta.MimeType = r.Header.Get("X-Upload-Content-Type")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if s.create {
		if no := e.store.checkCreate(s.meta); no != nil {
			no.write(w)
			return
		}
	} else if f, ok := e.files[s.id]; !ok {
		notFound(w, s.id)
		return
	} else if f.CannotModify {
		denied().write(w)
		return
	}
	uid := e.Items.newID()
	e.sessions[uid] = s
	w.Header().Set("Location", "http://"+r.Host+r.URL.Path+"?uploadType=resumable&upload_id="+uid)
	w.WriteHeader(http.StatusOK)
}

func (e *resumable) handleChunk(w http.ResponseWriter, r *http.Request) {
	uid := r.URL.Query().Get("upload_id")
	e.mu.Lock()
	s := e.sessions[uid]
	e.mu.Unlock()
	if s == nil {
		writeError(w, http.StatusNotFound, "notFound", "no upload session "+uid)
		return
	}
	if e.answerDone(w, s) {
		return
	}
	from, end, status, ok := checkedChunkRange(w, r, s)
	if !ok {
		return
	}
	if !status && !e.takeChunk(w, r, s, from, end) {
		return
	}
	if e.answerDone(w, s) {
		return
	}
	e.replyHeld(w, uid, s)
}

func (e *resumable) answerDone(w http.ResponseWriter, s *session) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s.doneID == "" {
		return false
	}
	if f := e.files[s.doneID]; f != nil {
		writeJSON(w, e.Uploads.uploaded(f))
	} else {
		notFound(w, s.doneID)
	}
	return true
}

const chunkUnit = 256 << 10

const statusResumeIncomplete = 308

const chunkRead = 16 << 10

func (e *resumable) readChunk(r *http.Request) ([]byte, bool) {
	limit := -1
	e.mu.Lock()
	if after, ok := e.cutChunks.next(); ok {
		limit = after
	}
	e.mu.Unlock()

	body := e.store.room(max(r.ContentLength, 0))
	buf := make([]byte, chunkRead)
	for {
		want := len(buf)
		if limit >= 0 {
			want = min(want, limit-len(body))
			if want == 0 {
				return body, true
			}
		}
		n, err := r.Body.Read(buf[:want])
		if p := e.uploadPace.Load(); p != nil && p.rate > 0 && n > 0 {
			pause(r.Context(), time.Until(e.uploadLink.slot(n, p.rate)))
		}
		body = append(body, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return body, false
		}
		if err != nil {
			return body, true
		}
	}
}

func (e *resumable) finish(w http.ResponseWriter, uid string, s *session) {
	e.Uploads.lockAfterHold()
	defer e.mu.Unlock()
	if e.sessions[uid] != s || s.doneID != "" {
		writeError(w, http.StatusNotFound, "notFound", "no upload session "+uid)
		return
	}
	name := s.meta.Name
	var old *File
	if !s.create {
		if old = e.files[s.id]; old == nil {
			notFound(w, s.id)
			return
		}
		name = old.Name
	}
	if no := e.store.injected(name); no != nil {
		no.write(w)
		return
	}
	var f *File
	if s.create {
		if no := e.store.checkCreate(s.meta); no != nil {
			no.write(w)
			return
		}
		f = e.store.commitCreate(s.meta, s.data, hex.EncodeToString(s.sum.Sum(nil)))
	} else {
		f = e.store.commitUpdate(old, s.meta, s.data, hex.EncodeToString(s.sum.Sum(nil)))
	}
	s.doneID, s.data = f.ID, nil
	e.Uploads.answer(w, f)
}

func parseChunkRange(h string) (from, end, size int64, status bool, err error) {
	spec, ok := strings.CutPrefix(h, "bytes ")
	if !ok {
		return 0, 0, 0, false, errors.New("no bytes unit")
	}
	rng, tot, ok := strings.Cut(spec, "/")
	if !ok {
		return 0, 0, 0, false, errors.New("no size")
	}
	if size, err = strconv.ParseInt(tot, 10, 64); err != nil {
		return 0, 0, 0, false, err
	}
	if rng == "*" {
		return 0, 0, size, true, nil
	}
	a, b, ok := strings.Cut(rng, "-")
	if !ok {
		return 0, 0, 0, false, errors.New("no range")
	}
	if from, err = strconv.ParseInt(a, 10, 64); err != nil {
		return 0, 0, 0, false, err
	}
	last, err := strconv.ParseInt(b, 10, 64)
	return from, last + 1, size, false, err
}
