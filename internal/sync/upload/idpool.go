package upload

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func (f *IDs) wantIDs() {
	select {
	case f.wanted <- struct{}{}:
	default:
	}
}

func (f *IDs) Fill(ctx context.Context) error {
	n, err := filetree.New(f.store).PoolSize()
	if err != nil || n >= idLow {
		return err
	}
	ids, err := f.drive.GenerateIDs(ctx, idFill)
	if errors.Is(err, driveerrors.ErrReadOnly) {
		return nil
	}
	if err != nil {
		return err
	}
	return filetree.New(f.store).AddIDs(ids)
}

func (f *IDs) Give(ctx context.Context, it stored.Item) (stored.Item, error) {
	if drivekinds.IsLocalKey(it.Parent) {
		return it, fmt.Errorf("the folder of %s has no fileId yet", it.Name)
	}
	id, err := f.takeID(ctx)
	if err != nil {
		return it, err
	}
	f.wantIDs()

	rebind := func() error {
		return f.shown.Made(func(v database.Visible) error { return Rebind(v.Store, it, id) })
	}
	if it.Kind == drivekinds.KindFile {
		err = f.edits.Recorder.LinkID(it, id, rebind)
	} else {
		err = rebind()
	}
	if err != nil {
		return it, err
	}
	f.unlinkOldName(it, id)
	return f.store.ByIno(it.Ino)
}

func (f *IDs) takeID(ctx context.Context) (string, error) {
	id, err := filetree.New(f.store).TakeID()
	if errors.Is(err, filetree.ErrNoIDs) {

		if err = f.Fill(ctx); err == nil {
			id, err = filetree.New(f.store).TakeID()
		}
	}
	return id, err
}

func (f *IDs) unlinkOldName(it stored.Item, id string) {
	if it.Kind != drivekinds.KindFile {
		return
	}
	err := f.local.UnlinkLocal(it.Ino, it.ID)
	if err == nil {
		err = lostfound.Finished(f.store, id)
	}
	if err != nil {

		f.log.Error("drop the old name of a file's content", "id", it.ID, "err", err)
	}
}
