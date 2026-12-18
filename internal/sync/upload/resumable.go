package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/linkspeed"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const resumableFrom = 100 << 20

func (f *transfer) sessionThreshold() int64 {
	if f.o.ResumableFrom > 0 {
		return f.o.ResumableFrom
	}
	return resumableFrom
}

const maxStalls = 3

var errOutdated = errors.New("written during the upload")

type snapshot struct {
	id    string
	gen   int64
	size  int64
	mtime time.Time
	fd    *os.File

	opts []driveupload.Option

	open int64

	openMD5  string
	openHash uint64
}

func (s snapshot) sentHash(sum localcontent.Sum) uint64 {
	if s.openMD5 != "" {
		return s.openHash
	}
	return sum.Hash
}

func (f *transfer) sendResumable(
	ctx context.Context, it stored.Item, st *editstate.State, snap snapshot, create bool,
) (*driveapi.File, localcontent.Sum, stored.Sent, error) {
	traced := f.upMeter.Trace(ctx)
	ses, p, err := f.openSession(traced, it, st, snap, create)
	if err != nil {
		return nil, localcontent.Sum{}, stored.Sent{}, err
	}
	u := &resumeUpload{it: it, st: st, snap: snap, create: create, ses: ses, p: p}
	for u.p.Done == nil {
		if err := f.resumeStep(ctx, traced, u); err != nil {
			return nil, localcontent.Sum{}, stored.Sent{}, err
		}
	}
	sum := u.tail.sum
	if u.tail.bytes == nil {

		if sum, err = localcontent.Sums(snap.fd, snap.size); err != nil {
			return nil, sum, stored.Sent{}, err
		}
	}
	return u.p.Done, sum, sentBySession(it, u.ses, create), nil
}

func (f *transfer) openSession(
	traced context.Context, it stored.Item, st *editstate.State, snap snapshot, create bool,
) (stored.Session, driveupload.Progress, error) {
	ses, err := f.store.Local().UploadSession(it.Ino)
	if err != nil {
		return stored.Session{}, driveupload.Progress{}, err
	}
	if ses.Address != "" {
		p, err := f.sender.UploadStatus(traced, ses.Address, snap.size)
		if !errors.Is(err, driveerrors.ErrSessionGone) {
			return ses, p, err
		}
		f.log.Info("Drive forgot the upload session, the upload starts again", "id", it.ID)
	}
	ses, err = f.newSession(traced, it, st, snap, create)
	return ses, driveupload.Progress{}, err
}

func (f *transfer) newSession(
	traced context.Context, it stored.Item, st *editstate.State, snap snapshot, create bool,
) (stored.Session, error) {
	sent := sentBy(it, create, snap.mtime)
	ses := stored.Session{Name: sent.Name, Parent: sent.Parent, Mtime: sent.Mtime}
	var err error
	if create {
		ses.Address, err = f.sender.StartCreate(traced, it.ID, it.Name, it.Parent, newMime(it), snap.mtime, snap.size,
			snap.opts...)
	} else {
		ses.Address, err = f.sender.StartUpdate(traced, it.ID, it.Mime, snap.mtime, snap.size, snap.opts...)
	}
	if err != nil {
		return stored.Session{}, err
	}
	return ses, f.keepSession(it.Ino, st, snap.gen, ses)
}

const chunkUnit = 256 << 10

func tailFrom(size int64) int64 { return (size - 1) / chunkUnit * chunkUnit }

func (f *transfer) sendChunk(
	ctx context.Context, addr string, off int64, snap snapshot, tail sealed,
) (driveupload.Progress, error) {
	if off >= snap.size {
		return f.sender.UploadStatus(f.upMeter.Trace(ctx), addr, snap.size)
	}
	if f.o.Chunk != nil {
		_ = f.o.Chunk(strconv.FormatInt(off, 10))
	}
	from := tailFrom(snap.size)
	var n int64
	var content io.Reader
	if off < from {

		end := (off + f.upMeter.Share(f.o.TransferTime) + chunkUnit - 1) / chunkUnit * chunkUnit
		n = min(end, from) - off
		content = io.NewSectionReader(snap.fd, off, n)
	} else {
		n = snap.size - off
		content = bytes.NewReader(tail.bytes[off-from:])
	}
	body := &meteredReader{r: content, m: &f.upMeter}
	p, err := f.sender.SendChunk(ctx, addr, off, n, snap.size, body)
	body.done(err == nil, n)
	return p, err
}

func (f *transfer) keepSession(ino stored.Ino, st *editstate.State, gen int64, ses stored.Session) error {
	kept, err := st.KeepSession(gen, func() error { return f.rows.setUploadSession(ino, ses) })
	if err == nil && !kept {
		err = errOutdated
	}
	return err
}

type meteredReader struct {
	r       io.Reader
	m       *linkspeed.Meter
	mu      sync.Mutex
	started bool
	ended   bool
}

func (r *meteredReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	if n > 0 && !r.started && !r.ended {
		r.started = true
		r.m.Arrive(0, true, clock.Real{}.Now())
	}
	return n, err
}

func (r *meteredReader) done(ok bool, n int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = true
	if !r.started {
		return
	}
	if !ok {
		n = 0
	}
	r.m.Answered(int(n), clock.Real{}.Now())
}
