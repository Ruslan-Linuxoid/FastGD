package filesystem

import (
	"context"
	"errors"
	"sync"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type handle struct {
	ino    stored.Ino
	writer bool

	mu   sync.RWMutex
	r    *contentcache.Reader
	page []byte
}

const openTries = 3

func (f *files) Open(ctx context.Context, ino uint64, flags uint32) (uint64, error) {
	for try := 1; ; try++ {
		fh, err := f.openOnce(ctx, ino, flags)
		if !errors.Is(err, contentcache.ErrStale) {
			return fh, err
		}
		if try >= openTries {
			return 0, f.look.eio("open", err, "ino", ino)
		}
	}
}

func (f *files) openOnce(ctx context.Context, ino uint64, flags uint32) (uint64, error) {
	it, gen, err := f.look.settledFile(ctx, ino)
	if err != nil {
		return 0, err
	}
	switch it.Kind {
	case drivekinds.KindDir:
		return 0, syscall.EISDIR
	case drivekinds.KindDoc:
		return f.openLink(it, flags)
	}
	if it, err = f.edits.TakenUp(it); err != nil {

		return 0, f.look.eio("open", err, "id", it.ID)
	}
	return f.open(ctx, it, gen, flags)
}

func (f *files) open(ctx context.Context, it stored.Item, gen uint64, flags uint32) (uint64, error) {
	writer := isWrite(flags) || flags&syscall.O_TRUNC != 0
	if err := f.openAllowed(it, flags, writer); err != nil {
		return 0, err
	}
	r, file, err := openContent(f.state, it, gen)
	if errors.Is(err, contentcache.ErrStale) {
		return 0, err
	}
	if err != nil {
		return 0, f.look.eio("open", err, "id", it.ID)
	}
	if writer {
		f.edits.Changes.AddWriter(it)
	}
	fh := f.handles.Add(it.Ino, &handle{ino: it.Ino, r: r, writer: writer})
	if err := f.cutOnOpen(ctx, it, flags, file); err != nil {
		f.Release(fh)
		return 0, err
	}
	return fh, nil
}

func (f *files) readLocal(ctx context.Context, it stored.Item, dest []byte, off int64) (int, error) {
	var n int
	err := f.edits.Bases.WithBase(ctx, it.Ino, func() (err error) {
		n, err = f.edits.Bases.ReadLocal(ctx, f.edits.Bases.Local(it), dest, off)
		return err
	})
	switch {
	case errors.Is(err, context.Canceled):
		return 0, syscall.EINTR
	case err != nil:
		return 0, f.look.eio("read", err, "ino", it.Ino, "off", off)
	}
	return n, nil
}

func (f *files) Read(ctx context.Context, fh uint64, off int64, dest []byte) (int, error) {
	h, ok := f.handles.Get(fh)
	if !ok {
		return 0, syscall.EBADF
	}
	if len(dest) == 0 {
		return 0, nil
	}
	if h.page != nil {
		return readPage(h.page, off, dest), nil
	}
	if h.writer {
		f.follow(ctx, h)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	var file contentcache.File
	if !h.r.Stale() {
		var n int
		var done bool
		var err error
		if file, n, done, err = f.readFresh(ctx, h, dest, off); done {
			return n, err
		}
	}
	n, err := h.r.ReadAt(ctx, file, dest, off)
	if errors.Is(err, contentcache.ErrLocal) {

		it, err := f.look.item(uint64(h.ino))
		if err != nil {
			return 0, err
		}
		return f.readLocal(ctx, it, dest, off)
	}
	if err := f.readFailure(err, h.ino, off); err != nil {
		return 0, err
	}
	return n, nil
}

func (f *files) follow(ctx context.Context, h *handle) {
	h.mu.RLock()
	stale := h.r.Stale()
	h.mu.RUnlock()
	if !stale {
		return
	}
	r, err := f.reopen(ctx, uint64(h.ino))
	if err != nil {

		return
	}
	h.mu.Lock()
	old := h.r
	h.r = r
	h.mu.Unlock()
	old.Close()
}

func (f *files) reopen(ctx context.Context, ino uint64) (*contentcache.Reader, error) {
	for try := 1; ; try++ {
		it, gen, err := f.look.settledFile(ctx, ino)
		if err != nil {
			return nil, err
		}
		r, _, err := openContent(f.state, it, gen)
		if !errors.Is(err, contentcache.ErrStale) || try >= openTries {
			return r, err
		}
	}
}

func openContent(f *state, it stored.Item, gen uint64) (*contentcache.Reader, contentcache.File, error) {
	file := f.edits.FileOf(it)
	file.Gen = gen
	r, err := f.cache.Open(file)
	return r, file, err
}

func (f *files) Release(fh uint64) {
	h, ok := f.handles.Remove(fh)
	if !ok {
		return
	}
	h.mu.Lock()
	if h.r != nil {
		h.r.Close()
	}
	h.mu.Unlock()
	if h.writer {
		f.edits.Changes.CloseWriter(h.ino)
	}
	f.conflicts.ForgetUnused(h.ino)
}
