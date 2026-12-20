package filesystem

import (
	"context"
	"errors"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/shownnames"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func isWrite(flags uint32) bool {
	acc := flags & syscall.O_ACCMODE
	return acc == syscall.O_WRONLY || acc == syscall.O_RDWR
}

func (f *files) Create(parent uint64, name string, flags uint32) (Attr, uint64, error) {
	it, err := f.create(parent, name, drivekinds.KindFile)
	if err != nil {
		return Attr{}, 0, err
	}

	unmade := func(err error) error {
		if terr := f.shown.Local(func(v database.Visible) error { return f.look.trash(v, it) }, it); terr != nil {
			f.log.Error("take back a file whose create failed", "id", it.ID, "err", terr)
		}
		return err
	}
	if err := f.edits.Create(it.ID); err != nil {
		return Attr{}, 0, unmade(f.look.eio("create", err, "name", name))
	}

	fh, err := f.open(context.Background(), it, 0, flags)
	if err != nil {
		return Attr{}, 0, unmade(err)
	}
	return f.look.attrOf(it, ""), fh, nil
}

func (f *files) Mkdir(parent uint64, name string) (Attr, error) {
	it, err := f.create(parent, name, drivekinds.KindDir)
	if err != nil {
		return Attr{}, err
	}
	return f.look.attrOf(it, ""), nil
}

func (f *files) create(parent uint64, name string, kind drivekinds.Kind) (stored.Item, error) {
	p, err := f.look.item(parent)
	if err != nil {
		return stored.Item{}, err
	}
	if err := f.checkCreateName(p, name, kind); err != nil {
		return stored.Item{}, err
	}
	if err := f.checkCreateRights(p, kind); err != nil {
		return stored.Item{}, err
	}
	if err := f.seals.RefuseUnmarked(f.opt.Clock.Now(), f.seals.RefusedCreate(p.ID), "make an item"); err != nil {
		return stored.Item{}, err
	}
	now := localedits.DriveTime(f.opt.Clock.Now())
	driveName := shownnames.DriveName(name)
	mime := driveapi.MimeFolder
	if kind == drivekinds.KindFile {
		mime = driveapi.MimeFor(driveName)
	}

	made := stored.Item{Kind: kind, Mime: mime, Name: driveName, Mtime: now, Ctime: now,
		Service: serviceIn(p, driveName)}

	var it stored.Item
	err = f.shown.Made(func(v database.Visible) (err error) {
		it, err = f.edits.Changes.Create(v, made, p.Ino, upload.EmptyIdle)
		return err
	})
	if errors.Is(err, database.ErrNotFound) {
		return stored.Item{}, syscall.ENOENT
	}
	if err != nil {
		return stored.Item{}, f.look.eio("create", err, "name", name)
	}
	return it, nil
}

func (f *files) checkCreateName(p stored.Item, name string, kind drivekinds.Kind) error {
	if p.Kind != drivekinds.KindDir {
		return syscall.ENOTDIR
	}
	if err := checkName(name); err != nil {
		return err
	}
	if kind == drivekinds.KindFile && drivekinds.IsLinkName(name) {

		return syscall.EPERM
	}
	if _, err := f.store.Lookup(p.ID, name); err == nil {
		return syscall.EEXIST
	}
	return nil
}

func (f *files) checkCreateRights(p stored.Item, kind drivekinds.Kind) error {
	if fixedIn(p) {
		return syscall.EPERM
	}
	if err := lostfound.MayCreateIn(p); err != nil {
		return errno(err)
	}
	if p.Denied.Has(drivekinds.DenyAddChildren) {
		return f.look.lacksRight("add an item to the folder", p, "canAddChildren")
	}
	levels := 0
	if kind == drivekinds.KindDir {
		levels = 1
	}
	return f.look.roomIn(p, levels)
}

func (f *files) Write(ctx context.Context, fh uint64, off int64, data []byte) (int, error) {
	h, ok := f.handles.Get(fh)
	if !ok || !h.writer {
		return 0, syscall.EBADF
	}
	it, err := f.look.settledItem(ctx, uint64(h.ino))
	if err != nil {
		return 0, err
	}

	need := int64(len(data)) + 2*sparse.HoleUnit()
	if !it.ContentLocal() {
		need = int64(len(data)) + it.Size
	}
	if !f.cache.RoomFor(need) {
		if !f.noRoom.Swap(true) {
			f.log.Warn("no room on the disk of the cache: writes into the mount get ENOSPC until it has room", "id", it.ID,
				"bytes", len(data))
		}
		return 0, syscall.ENOSPC
	}
	f.noRoom.Store(false)
	write := func() error { return f.edits.Changes.Write(ctx, it, off, data) }
	if err := drivechanges.Edit(ctx, f.changes, it.ID, write); err != nil {
		return 0, f.editErrno(ctx, "write", it, err)
	}
	return len(data), nil
}

func (f *files) editErrno(ctx context.Context, what string, it stored.Item, err error) error {
	if ctx.Err() != nil {
		return syscall.EINTR
	}

	en, refused := err.(syscall.Errno)
	switch {
	case refused:
		return en
	case errors.Is(err, localedits.ErrDenied):
		return syscall.EACCES
	case errors.Is(err, database.ErrNotFound):
		return errno(err)
	}
	return f.look.eio(what, err, "id", it.ID)
}

func (f *files) Truncate(ctx context.Context, ino uint64, size int64) error {
	it, err := f.look.settledItem(ctx, ino)
	if err != nil {
		return err
	}
	if it, err = f.edits.TakenUp(it); err != nil {
		return f.look.eio("truncate", err, "id", it.ID)
	}
	if err := f.truncateAllowed(it, size); err != nil {
		return err
	}
	if err := f.seals.RefuseUnmarked(f.opt.Clock.Now(), f.seals.RefusedWrite(it), "cut the file"); err != nil {
		return err
	}
	cut := func() error { return f.edits.Changes.Truncate(ctx, it, size) }
	if err := drivechanges.Edit(ctx, f.changes, it.ID, cut); err != nil {
		return f.editErrno(ctx, "truncate", it, err)
	}
	return nil
}

func (f *files) truncateAllowed(it stored.Item, size int64) error {
	if it.Denied.Has(drivekinds.DenyDownload) && size != 0 && (!it.ContentLocal() || it.Base != 0) {

		return f.look.lacksRight("download the file to cut it", it, "canDownload")
	}

	switch it.Kind {
	case drivekinds.KindFile:
	case drivekinds.KindDoc:
		return syscall.EACCES
	default:
		return syscall.EISDIR
	}
	return nil
}

func (f *files) Fsync(fh uint64) error {
	h, ok := f.handles.Get(fh)
	if !ok {
		return syscall.EBADF
	}
	if f.edits.Keeper.StateIf(h.ino) == nil {
		return nil
	}
	it, err := f.look.item(uint64(h.ino))
	if err != nil {
		return err
	}
	if err := f.edits.Changes.Sync(it); err != nil {
		return f.look.eio("fsync", err, "id", it.ID)
	}
	return nil
}

func (f *files) SetMtime(ino uint64, mtime time.Time) error {
	mtime = localedits.DriveTime(mtime)
	it, err := f.look.item(ino)
	if err != nil {
		return err
	}
	if it.Kind == drivekinds.KindDoc {

		return syscall.EACCES
	}
	if it.Denied.Has(drivekinds.DenyModify) {

		return f.look.lacksRight("set the time of the file", it, "canModifyContent")
	}
	if err := f.edits.Keeper.SetMtime(it.Ino, mtime); err != nil {
		return f.look.eio("set mtime", err, "id", it.ID)
	}
	return nil
}
