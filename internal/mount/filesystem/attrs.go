package filesystem

import (
	"errors"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

type Attr struct {
	Ino   uint64
	Mode  uint32
	Size  int64
	Mtime time.Time
	UID   uint32
	GID   uint32

	Uncached bool

	NameUncached bool

	Removed bool
}

type DirEntry struct {
	Name string
	Attr Attr
}

func (f *lookup) attr(it stored.Item) (Attr, error) {
	link := ""
	if it.Kind == drivekinds.KindShortcut {
		var err error
		if link, err = f.store.db.Link(it); err != nil && !errors.Is(errno(err), syscall.ENOENT) {
			return Attr{}, f.eio("read the target of a shortcut", err, "id", it.ID)
		}
	}
	return f.attrOf(it, link), nil
}

const writeBits = 0o222

func (f *lookup) attrOf(it stored.Item, link string) Attr {
	a := Attr{Ino: uint64(it.Ino), Size: it.Size, Mtime: it.Mtime, UID: f.opt.UID, GID: f.opt.GID, Removed: it.Trashed}
	if size, mtime, ok := f.edits.Keeper.Seen(it.Ino); ok {
		a.Size, a.Mtime = size, mtime
	}

	switch it.Kind {
	case drivekinds.KindDir:
		a.Mode = syscall.S_IFDIR | f.opt.DirMode
		a.Size = 0
	case drivekinds.KindShortcut:
		a.Mode = syscall.S_IFLNK | 0o777

		a.Uncached = link == "" || len(link) >= maxLink
		a.Size = int64(len(link))
	case drivekinds.KindDoc:

		a.Mode = syscall.S_IFREG | f.opt.FileMode&^writeBits
		a.Size = int64(len(linkPage(it)))
	default:
		a.Mode = syscall.S_IFREG | f.opt.FileMode
		if it.Denied.Has(drivekinds.DenyModify) {

			a.Mode = syscall.S_IFREG | f.opt.FileMode&^writeBits
		}
	}
	return a
}

func errno(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, database.ErrNotFound), errors.Is(err, database.ErrNotShown):
		return syscall.ENOENT
	case errors.Is(err, lostfound.ErrLostOnly):
		return syscall.EPERM
	}
	return syscall.EIO
}

func (f *lookup) item(ino uint64) (stored.Item, error) {
	it, err := f.store.db.ByIno(stored.Ino(ino))
	if err != nil {
		if !errors.Is(err, database.ErrNotFound) {
			f.log.Error("read item", "ino", ino, "err", err)
		}
		return stored.Item{}, errno(err)
	}
	return it, nil
}

func (f *nodes) GetAttr(ino uint64) (Attr, error) {
	it, err := f.look.item(ino)
	if err != nil {
		return Attr{}, err
	}
	return f.look.attr(it)
}

func (f *nodes) Lookup(parent uint64, name string) (Attr, error) {
	dir, it, err := f.look.child(parent, name)
	if err != nil {
		return Attr{}, err
	}
	a, err := f.look.attr(it)
	if err != nil {
		return Attr{}, err
	}
	a.NameUncached = kernelview.SecondName(dir, it)
	return a, nil
}

func (f *nodes) ReadDir(ino uint64) ([]DirEntry, error) {
	p, err := f.look.item(ino)
	if err != nil {
		return nil, err
	}
	if p.Kind != drivekinds.KindDir {
		return nil, syscall.ENOTDIR
	}
	entries, err := f.store.Children(p.ID)
	if err != nil {
		return nil, f.look.eio("readdir", err, "parent", p.ID)
	}
	out := make([]DirEntry, len(entries))
	for i, e := range entries {
		out[i] = DirEntry{Name: e.Display, Attr: f.look.attrOf(e.Item, e.Link)}
		out[i].Attr.NameUncached = kernelview.SecondName(p, e.Item)
	}
	return out, nil
}
