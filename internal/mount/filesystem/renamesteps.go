package filesystem

import (
	"context"
	"errors"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
	"golang.org/x/sys/unix"
)

type renaming struct {
	src, dst stored.Item
	newName  string
	name     string
	service  *bool
	placed   stored.Item
	flags    uint32
}

func (f *names) planMove(srcDir, src, dst stored.Item, newName string, flags uint32) (renaming, error) {
	if err := f.checkPlaces(srcDir, src, dst); err != nil {
		return renaming{}, err
	}
	if err := f.roomForMove(src, srcDir, dst); err != nil {
		return renaming{}, err
	}
	if src.Kind == drivekinds.KindFile && drivekinds.IsLinkName(newName) {

		return renaming{}, syscall.EPERM
	}
	driveName, err := f.moveName(src, newName)
	if err != nil {
		return renaming{}, err
	}
	if err := f.checkMoveRights(src, srcDir, dst, driveName); err != nil {
		return renaming{}, err
	}

	service, err := serviceAfterMove(f.store.db, src, dst, driveName)
	if errors.Is(err, errHoldsDriveItems) {
		return renaming{}, syscall.EPERM
	}
	if err != nil {
		return renaming{}, f.look.eio("rename", err, "id", src.ID)
	}
	placed := stored.Item{Parent: dst.ID, Name: driveName, Mime: src.Mime}
	return renaming{src: src, dst: dst, newName: newName, name: driveName, service: service, placed: placed,
		flags: flags}, nil
}

func (f *names) checkMoveInto(src, srcDir, dst stored.Item) error {
	if dst.Kind != drivekinds.KindDir {
		return syscall.ENOTDIR
	}
	if err := lostfound.MayMove(src, srcDir, dst); err != nil {
		return errno(err)
	}
	if src.Kind != drivekinds.KindDir {
		return nil
	}
	inside, err := f.under(dst.ID, src.ID)
	if err != nil {
		return err
	}
	if inside {
		return syscall.EINVAL
	}
	return nil
}

func (f *names) roomForMove(src, srcDir, dst stored.Item) error {
	if dst.Ino == srcDir.Ino {
		return nil
	}
	levels, err := f.limits.Levels(src)
	if err != nil {
		return f.look.eio("rename", err, "id", src.ID)
	}
	return f.look.roomIn(dst, levels)
}

func (f *names) moveName(src stored.Item, newName string) (string, error) {
	driveName := stored.DriveNameOf(src, newName)
	shown, err := f.store.db.ShownNameOf(src)
	if err != nil {

		return "", f.look.eio("rename", err, "id", src.ID)
	}
	if shown == newName {

		driveName = src.Name
	}
	return driveName, nil
}

func (f *names) renameTo(mv renaming) error {
	target, err := f.store.Lookup(mv.dst.ID, mv.newName)
	switch {
	case err == nil && target.Ino == mv.src.Ino:
		return nil
	case err == nil:
		return f.renameOver(mv, target)
	case !errors.Is(err, database.ErrNotFound):
		return f.look.eio("rename", err, "name", mv.newName)
	}
	err = f.shown.Local(func(v database.Visible) error {
		if err := conflicts.Rename(v, mv.src, into(mv), mv.name, mv.service); err != nil {
			return f.moveErr(err, mv)
		}
		if mv.service != nil {
			f.edits.Keeper.Recount()
		}
		return nil
	}, mv.src, mv.placed)
	if err == nil {

		if now, err := f.store.db.ShownNameOf(mv.src); err != nil || now != mv.newName {
			f.shown.Named(mv.dst.Ino, mv.newName)
		}
	}
	return err
}

func (f *names) renameOver(mv renaming, target stored.Item) error {
	if mv.flags&unix.RENAME_NOREPLACE != 0 {
		return syscall.EEXIST
	}
	if err := f.replaceable(mv.src, target); err != nil {
		return err
	}
	if mv.src.Service && mv.service == nil && target.RExists {

		mv.service = new(bool)
	}
	toDrive := !mv.src.Service
	if mv.service != nil {
		toDrive = !*mv.service
	}
	return f.shown.Local(func(v database.Visible) error {
		return f.replaceTarget(v, mv, target, toDrive)
	}, mv.src, mv.placed, target)
}

func (f *names) replaceTarget(v database.Visible, mv renaming, target stored.Item, toDrive bool) error {
	if replaced, err := replaceSwapping(f, v, mv, target, toDrive); replaced || err != nil {
		return err
	}
	why := ""
	if toDrive {

		swapped, w, err := f.swapInto(v, mv.src, target, into(mv), mv.name)
		if err != nil {
			return f.moveErr(err, mv)
		}
		if swapped {
			return nil
		}
		why = w
	}
	if target.Denied.Has(drivekinds.DenyTrash) {
		return syscall.EACCES
	}
	replace := conflicts.Replace
	if why != "" {

		replace = saveover.Replace
	}
	if err := replace(v, mv.src, target.Ino, into(mv), mv.name, mv.service); err != nil {
		return f.moveErr(err, mv)
	}
	f.edits.Keeper.Recounted(target.Ino)
	f.conflicts.ForgetUnused(target.Ino)
	if mv.service != nil {
		f.edits.Keeper.Recount()
	}
	return nil
}

func (f *names) swapInto(
	v database.Visible, src, target stored.Item, parent filetree.Folder, name string,
) (swapped bool, why string, err error) {
	if !saveover.Swappable(src, target) {
		return false, "", nil
	}
	return f.edits.Recorder.Swap(context.Background(), src, target, true, f.handles.Opened,
		func(src, target stored.Item) error {
			return conflicts.Swap(v, src, target, parent, name)
		})
}

func (f *names) moveErr(err error, mv renaming) error {
	switch {
	case errors.Is(err, syscall.EXDEV):
		return syscall.EXDEV
	case errors.Is(err, errRekeyed):
		return errRekeyed
	}
	return f.look.eio("rename", err, "id", mv.src.ID)
}

func replaceSwapping(f *names, v database.Visible, mv renaming, target stored.Item, toDrive bool) (bool, error) {
	saved, ok, err := saveover.Target(f.store.db.Read(), target.Ino)
	if err != nil {
		return false, f.look.eio("rename", err, "id", mv.src.ID)
	}
	if !ok || !toDrive || mv.src.Kind != drivekinds.KindFile {
		return false, nil
	}
	if err := saveover.ReplaceSaved(v, mv.src, target.Ino, saved, into(mv), mv.name, mv.service); err != nil {
		return false, f.moveErr(err, mv)
	}
	f.edits.Keeper.Recounted(target.Ino)
	f.conflicts.ForgetUnused(target.Ino)
	return true, nil
}
