package driveemulator

import (
	"crypto/md5"
	"encoding/hex"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/refusals"
)

const (
	MimeFolder   = "application/vnd.google-apps.folder"
	MimeShortcut = "application/vnd.google-apps.shortcut"
	googlePrefix = "application/vnd.google-apps."
)

func writeAbusive(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "cannotDownloadAbusiveFile",
		"This file has been identified as malware or spam and cannot be downloaded.")
}

func ViewLink(mimeType, id string) string {
	return "https://docs.google.com/" + strings.TrimPrefix(mimeType, googlePrefix) + "/d/" + id + "/edit"
}

const Email = "user@example.com"

func md5Hex(b []byte) string {

	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

type Request struct {
	Method string
	Path   string
	Query  url.Values
	Range  string

	ContentRange string
}

type Emulator struct{ *state }

type Option func(*Emulator)

func WithClock(c clock.Clock) Option { return func(e *Emulator) { e.clock = c } }

func WithPageMax(n int) Option { return func(e *Emulator) { e.pageMax = n } }

func New(opts ...Option) *Emulator {
	s := &state{
		clock: clock.Real{},

		rng:         rand.New(rand.NewPCG(1, 2)),
		files:       map[string]*File{},
		Limits:      &refusals.Limits{},
		revisionLog: revisionLog{revs: map[string][]*revision{}},
		downloads:   downloads{stallAfter: -1},
		uploadState: uploadState{reserved: map[string]bool{}},

		sessionState: sessionState{sessions: map[string]*session{}},
	}
	s.parts = parts{Items: &items{s}, store: &store{s}, API: &api{s}, Media: &media{s}, Uploads: &uploads{s},
		Sessions: &resumable{s}}
	e := &Emulator{s}
	for _, o := range opts {
		o(e)
	}
	now := e.Items.now()
	e.root = e.Items.newID()
	e.files[e.root] = &File{ID: e.root, Name: "My Drive", MimeType: MimeFolder, Created: now, Modified: now,
		kept: kept{Version: 1}}
	e.API.routes()
	return e
}

func requestTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {

		year, rest, ok := strings.Cut(s, "-")
		y, yerr := strconv.Atoi(year)
		if !ok || len(year) <= 4 || strings.Trim(year, "0123456789") != "" || yerr != nil {
			return time.Time{}, err
		}
		r, rerr := time.Parse(time.RFC3339Nano, "2000-"+rest)
		if rerr != nil {
			return time.Time{}, err
		}
		t = time.Date(y, r.Month(), r.Day(), r.Hour(), r.Minute(), r.Second(), r.Nanosecond(), r.Location())
		if t.Day() != r.Day() {

			return time.Time{}, err
		}
	}
	return t.UTC().Truncate(time.Millisecond), nil
}

func (e *Emulator) Root() string { return e.root }

func (e *Emulator) Mkdir(parent, name string) string {
	return e.Put(File{Name: name, MimeType: MimeFolder, Parents: []string{parent}})
}

func (e *Emulator) WriteGoogleFile(parent, name, mimeType string) string {
	return e.Put(File{Name: name, MimeType: mimeType, Parents: []string{parent}})
}

func (e *Emulator) WriteFile(parent, name string, content []byte) string {
	return e.Put(File{Name: name, MimeType: "application/octet-stream", Parents: []string{parent}, Content: content})
}

func (e *api) OnListPage(fn func(n int)) {
	e.faults.over(stepListPage, func(_ string, n int) int {
		if fn != nil {
			fn(n)
		}
		return 0
	})
}

func (e *Emulator) SetOffline(on bool) { e.offline.Store(on) }

func (e *Emulator) SetMediaDelay(d time.Duration) { e.mediaDelay.Store(int64(d)) }

func (e *media) SetMediaRate(bytesPerSecond int64) { e.mediaRate.Store(bytesPerSecond) }

type cuts struct{ count, after int }

func (c *cuts) next() (after int, ok bool) {
	if c.count == 0 {
		return 0, false
	}
	if c.count > 0 {
		c.count--
	}
	return c.after, true
}

func (e *items) locked(f func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	f()
}

func (e *items) now() time.Time { return e.clock.Now().UTC().Truncate(time.Millisecond) }

const idChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func (e *items) newID() string {
	var b strings.Builder
	b.WriteByte('1')
	for range 32 {
		b.WriteByte(idChars[e.rng.IntN(len(idChars))])
	}
	return b.String()
}
