package filesystem

import (
	"context"
	"errors"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (f *files) openAllowed(it stored.Item, flags uint32, writer bool) error {
	if writer && it.Denied.Has(drivekinds.DenyModify) {
		return f.look.lacksRight("change the file", it, "canModifyContent")
	}

	whole := it.ContentLocal() && it.Base == 0
	anew := flags&syscall.O_ACCMODE == syscall.O_WRONLY && flags&syscall.O_TRUNC != 0
	if it.Denied.Has(drivekinds.DenyDownload) && !whole && !anew {
		return f.look.lacksRight("download the file", it, "canDownload")
	}
	if writer {
		return f.seals.RefuseUnmarked(f.opt.Clock.Now(), f.seals.RefusedWrite(it), "write the file")
	}
	return nil
}

func (f *files) cutOnOpen(ctx context.Context, it stored.Item, flags uint32, file contentcache.File) error {
	if flags&syscall.O_TRUNC == 0 {
		return nil
	}

	if file.Size == 0 {
		return f.SetMtime(uint64(it.Ino), f.opt.Clock.Now())
	}

	return f.Truncate(ctx, uint64(it.Ino), 0)
}

func (f *files) readFresh(ctx context.Context, h *handle, dest []byte, off int64) (
	file contentcache.File, n int, done bool, err error,
) {
	it, err := f.look.settledItem(ctx, uint64(h.ino))
	switch {
	case err == nil && it.ContentLocal():

		f.edits.Changes.Flushed(it.Ino)
		n, err = f.readLocal(ctx, it, dest, off)
		return file, n, true, err
	case err == nil:
		file = f.edits.FileOf(it)
		return file, 0, off >= file.Size, nil

	case !h.r.Stale():
		return file, 0, true, err
	}
	return file, 0, false, nil
}

func (f *files) readFailure(err error, ino stored.Ino, off int64) error {
	switch {
	case errors.Is(err, context.Canceled):
		return syscall.EINTR
	case errors.Is(err, contentcache.ErrStale):
		return syscall.EIO
	case errors.Is(err, driveerrors.ErrAbusive):
		return syscall.EACCES
	case err != nil:
		return f.look.eio("read", err, "ino", ino, "off", off)
	}
	return nil
}

func (f *lookup) settledItem(ctx context.Context, ino uint64) (it stored.Item, err error) {
	err = f.opt.Queue.Reading(ctx, actionqueue.File(ino), func() error {
		it, err = f.item(ino)
		return err
	})
	return it, heldErr(err)
}

func (f *lookup) settledFile(ctx context.Context, ino uint64) (it stored.Item, gen uint64, err error) {
	err = f.opt.Queue.Reading(ctx, actionqueue.File(ino), func() error {
		if it, err = f.item(ino); err != nil {
			return err
		}
		gen, err = f.cache.Generation(it.Ino)
		return err
	})
	if err == nil {
		err = f.killed(OpenStep)
	}
	return it, gen, heldErr(err)
}

func heldErr(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return syscall.EINTR
	case errors.Is(err, actionqueue.ErrStopped):
		return syscall.EIO
	}
	return err
}
