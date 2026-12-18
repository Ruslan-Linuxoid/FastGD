package filesystem

import (
	"context"
	"errors"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const whyMirrorBoth = "the file was changed both in the mirror on the computer and in Drive; " +
	"the mirror and Drive keep the version of Drive"

var errMirrorBusy = errors.New("the file goes to Drive now")

func (f *FS) Polled() bool { return f.seals.Ready() }

func (f *FS) itemBelow(id, rel string) (stored.Item, error) {
	it, err := f.store.db.ByID(id)
	for name := range strings.SplitSeq(rel, "/") {
		if err != nil {
			break
		}
		it, err = f.store.Lookup(it.ID, name)
	}
	return it, err
}

func (f *FS) TrashBelow(ctx context.Context, id, rel string) error {
	if f.ReadOnly() {
		return driveerrors.ErrReadOnly
	}
	it, err := f.itemBelow(id, rel)
	if err != nil {
		return goneIsNone(err)
	}
	t, err := f.opt.Queue.Acquire(ctx, false, actionqueue.Name, actionqueue.File(uint64(it.Ino)))
	if err != nil {
		return err
	}
	defer t.Done()

	now, err := f.itemBelow(id, rel)
	if err != nil || now.Ino != it.Ino || now.ID != it.ID {
		return goneIsNone(err)
	}
	if now.Kind == drivekinds.KindDir {
		if full, err := filetree.New(f.store.db).HasChildren(now.ID); err != nil || full {
			return err
		}
	}
	return f.shown.Local(func(v database.Visible) error { return f.look.trash(v, now) }, now)
}

func goneIsNone(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return nil
	}
	return err
}

func (f *FS) ShelveWritten(ctx context.Context, id, rel string, write func() error) error {
	if f.ReadOnly() {
		return driveerrors.ErrReadOnly
	}

	defer f.shown.WaitTold()
	it, err := f.itemBelow(id, rel)
	if err != nil {
		return err
	}
	t, err := f.opt.Queue.Acquire(ctx, false, actionqueue.Conflict, actionqueue.File(uint64(it.Ino)))
	if err != nil {
		return err
	}

	defer f.conflicts.ForgetUnused(it.Ino)
	defer t.Done()
	if err := write(); err != nil {
		return err
	}
	if it, err = f.store.db.ByIno(it.Ino); err != nil {
		return err
	}
	if !it.ContentLocal() {

		return errMirrorBusy
	}
	remote, err := f.opt.Drive.Get(ctx, it.ID)
	if errors.Is(err, driveerrors.ErrNotFound) {
		remote, err = nil, nil
	}
	if err != nil {
		return err
	}
	return f.conflicts.ShelveOrDrop(ctx, it, remote, "", whyMirrorBoth)
}

func (f *FS) UnsentBelow(id string) (bool, error) { return filetree.New(f.store.db).UnsentBelow(id) }
