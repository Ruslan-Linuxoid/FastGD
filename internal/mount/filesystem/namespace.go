package filesystem

import (
	"errors"
	"syscall"
	"unicode/utf8"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/shownnames"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (f *lookup) child(parent uint64, name string) (dir, it stored.Item, err error) {
	if len(name) > shownnames.MaxName {
		return stored.Item{}, stored.Item{}, syscall.ENAMETOOLONG
	}
	dir, it, err = f.store.Child(parent, name)
	switch {
	case err != nil && dir.Ino == 0:
		if !errors.Is(err, database.ErrNotFound) {
			f.log.Error("read item", "ino", parent, "err", err)
		}
		return stored.Item{}, stored.Item{}, errno(err)
	case dir.Kind != drivekinds.KindDir:
		return stored.Item{}, stored.Item{}, syscall.ENOTDIR
	case err != nil:
		if !errors.Is(err, database.ErrNotFound) {
			f.log.Error("lookup", "parent", dir.ID, "name", name, "err", err)
		}
		return dir, stored.Item{}, errno(err)
	}
	return dir, it, nil
}

func (f *names) Unlink(parent uint64, name string) error {
	dir, it, err := f.look.child(parent, name)
	if err != nil {
		return err
	}
	if fixedIn(dir) {
		return syscall.EPERM
	}
	if it.Kind == drivekinds.KindDir {
		return syscall.EISDIR
	}
	return f.shown.Local(func(v database.Visible) error { return f.look.trash(v, it) }, it)
}

func (f *names) Rmdir(parent uint64, name string) error {
	dir, it, err := f.look.child(parent, name)
	if err != nil {
		return err
	}
	if fixedIn(dir) {
		return syscall.EPERM
	}
	if it.Kind != drivekinds.KindDir {
		return syscall.ENOTDIR
	}
	full, err := filetree.New(f.store.db).HasChildren(it.ID)
	if err != nil {
		return f.look.eio("rmdir", err, "id", it.ID)
	}
	if full {
		return syscall.ENOTEMPTY
	}
	return f.shown.Local(func(v database.Visible) error { return f.look.trash(v, it) }, it)
}

func (f *lookup) trash(v database.Visible, it stored.Item) error {
	if fixed(it) {
		return syscall.EPERM
	}
	if it.Denied.Has(drivekinds.DenyTrash) {

		return f.lacksRight("put the item in the trash", it, "canTrash")
	}
	if err := filetree.Trash(v, it.Ino); err != nil {
		return f.eio("trash", err, "id", it.ID)
	}
	f.edits.Keeper.Recounted(it.Ino)
	f.conflicts.ForgetUnused(it.Ino)
	return nil
}

func (f *names) forgetUnsent() error {
	items, err := filetree.New(f.store.db).Unsent()
	if err != nil {
		return err
	}
	for _, it := range items {
		f.conflicts.ForgetUnused(it.Ino)
	}
	return nil
}

func checkName(name string) error {
	if len(name) > shownnames.MaxName {

		return syscall.ENAMETOOLONG
	}
	if !utf8.ValidString(name) {

		return syscall.EILSEQ
	}
	return nil
}
