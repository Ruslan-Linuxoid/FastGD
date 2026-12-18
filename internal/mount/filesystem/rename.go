package filesystem

import (
	"errors"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"golang.org/x/sys/unix"
)

func (f *names) Rename(oldParent uint64, oldName string, newParent uint64, newName string, flags uint32) error {
	if flags&^unix.RENAME_NOREPLACE != 0 {

		return syscall.EINVAL
	}
	if err := checkName(newName); err != nil {
		return err
	}

	defer f.conflicts.DropNotes()
	for {
		err := f.renameOnce(oldParent, oldName, newParent, newName, flags)
		if !errors.Is(err, errRekeyed) {
			return err
		}
	}
}

func (f *names) renameOnce(oldParent uint64, oldName string, newParent uint64, newName string, flags uint32) error {
	srcDir, src, err := f.look.child(oldParent, oldName)
	if err != nil {
		return err
	}
	dst, err := f.look.item(newParent)
	if err != nil {
		return err
	}
	if err := f.seals.RefuseMove(f.opt.Clock.Now(), src, dst.ID); err != nil {
		return err
	}
	mv, err := f.planMove(srcDir, src, dst, newName, flags)
	if err != nil {
		return err
	}
	return f.renameTo(mv)
}

func (f *names) replaceable(src, target stored.Item) error {
	switch {
	case src.Kind == drivekinds.KindDir && target.Kind != drivekinds.KindDir:
		return syscall.ENOTDIR
	case src.Kind != drivekinds.KindDir && target.Kind == drivekinds.KindDir:
		return syscall.EISDIR
	case target.Kind == drivekinds.KindDir:
		full, err := filetree.New(f.store.db).HasChildren(target.ID)
		if err != nil {
			return f.look.eio("rename", err, "id", target.ID)
		}
		if full {
			return syscall.ENOTEMPTY
		}
	}
	return nil
}

func (f *names) under(id, dir string) (bool, error) {
	for depth := 0; id != ""; depth++ {
		if id == dir {
			return true, nil
		}
		if depth > drivekinds.WalkDepth {
			return false, syscall.ELOOP
		}
		it, err := f.store.db.ByID(id)
		if errors.Is(err, database.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, f.look.eio("rename: read a folder above the destination", err, "id", id)
		}
		id = it.Parent
	}
	return false, nil
}

func (f *names) checkMoveRights(src, from, to stored.Item, name string) error {
	if name != src.Name && src.Denied.Has(drivekinds.DenyRename) {
		return f.look.lacksRight("rename the item", src, "canRename")
	}
	if to.Ino == from.Ino {
		return nil
	}

	switch {
	case src.Kind == drivekinds.KindShortcut:
		return syscall.EACCES
	case src.Denied.Has(drivekinds.DenyMove):
		return f.look.lacksRight("move the item", src, "canMoveItemWithinDrive")
	case from.Denied.Has(drivekinds.DenyRemoveChildren):
		return f.look.lacksRight("take an item out of the folder", from, "canRemoveChildren")
	case to.Denied.Has(drivekinds.DenyAddChildren):

		return f.look.lacksRight("add an item to the folder", to, "canAddChildren")
	}
	return nil
}

var errRekeyed = errors.New("the item or its new folder took a fileId during the rename")

func into(mv renaming) filetree.Folder {
	return func(o filetree.Ops) (string, error) {
		src, err := o.Tx().ByIno(mv.src.Ino)
		if err != nil {
			return "", err
		}
		dst, err := o.Tx().ByIno(mv.dst.Ino)
		if err != nil {
			return "", err
		}
		if src.ID != mv.src.ID || dst.ID != mv.dst.ID {
			return "", errRekeyed
		}
		return dst.ID, checkSections(o.SectionOf, src, src.Parent, dst.ID)
	}
}

func (f *names) checkPlannedSections(src, srcDir, dst stored.Item) error {
	err := checkSections(filetree.New(f.store.db).SectionOf, src, srcDir.ID, dst.ID)
	switch {
	case err == nil || errors.Is(err, syscall.EXDEV):
		return err
	case errors.Is(err, database.ErrNotFound):
		return errRekeyed
	}
	return f.look.eio("the part of the mount of a folder", err, "from", srcDir.ID, "to", dst.ID)
}

func checkSections(sectionOf func(id string) (string, error), src stored.Item, from, to string) error {
	if from == to {
		return nil
	}
	a, err := sectionOf(from)
	if err != nil {
		return err
	}
	b, err := sectionOf(to)
	if err != nil {
		return err
	}
	switch {
	case a == b:
		return nil
	case a == drivekinds.SharedWithMeID || b == drivekinds.SharedWithMeID || src.Denied.Has(drivekinds.DenyOutOfDrive):
		return syscall.EXDEV
	}
	return nil
}

func (f *names) checkPlaces(srcDir, src, dst stored.Item) error {

	if fixed(src) || fixedIn(srcDir) || fixedIn(dst) {
		return syscall.EPERM
	}
	if err := f.checkMoveInto(src, srcDir, dst); err != nil {
		return err
	}
	return f.checkPlannedSections(src, srcDir, dst)
}

func (f *lookup) lacksRight(what string, it stored.Item, right string) error {
	f.limits.WarnRefused(quota.Refusal{ID: it.ID, Right: right, What: what}, "Drive does not let the user "+what,
		"name", it.Name, "id", it.ID, "lacks", right)
	return syscall.EACCES
}
