package upload

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
)

func (f *Uploads) reconcile(ctx context.Context, t *actionqueue.Ticket, it stored.Item) error {
	it, err := f.edits.Recorder.RecordPending(it)
	if err != nil {
		return err
	}
	var stop bool
	if it, stop, err = f.sendKeptFirst(it); err != nil || stop {
		return err
	}
	done, it, err := f.conflicts.Resolve(ctx, it)
	if err != nil || done || !it.Pending() {

		return err
	}
	if handled, err := f.reconcileStanding(ctx, t, it); handled {
		return err
	}
	return f.reconcileContent(ctx, t, it)
}

func (f *Uploads) sendKeptFirst(it stored.Item) (stored.Item, bool, error) {
	if it.Kind != drivekinds.KindFile || !it.Dirty || it.Trashed {
		return it, false, nil
	}

	it, err := f.edits.TakenUp(it)
	if err != nil {
		return it, false, err
	}
	kept, err := f.edits.Recorder.KeepSent(it)
	if err != nil || !kept {
		return it, false, err
	}
	it, err = f.store.ByIno(it.Ino)
	return it, err != nil || !it.AheadOfDrive(), err
}

func (f *Uploads) reconcileStanding(ctx context.Context, t *actionqueue.Ticket, it stored.Item) (bool, error) {
	standing := it.Standing()
	switch {
	case standing == stored.Broken:
		return true, fmt.Errorf("the item %s has flags that contradict each other", it.ID)
	case standing == stored.GoneInDoubt:
		return true, f.trashUnconfirmed(ctx, t, it)
	case it.Trashed:

		return true, f.sendMeta(ctx, t, it)
	case it.Kind == drivekinds.KindDir && standing == stored.ToCreate:
		return true, f.createFolder(ctx, t, it)
	case it.Kind == drivekinds.KindDir:
		return true, f.sendMeta(ctx, t, it)
	}
	return false, nil
}

func (f *Uploads) reconcileContent(ctx context.Context, t *actionqueue.Ticket, it stored.Item) error {
	if it.ContentLocal() {
		if err := f.tx.uploadFile(ctx, t, it); err != nil {
			return err
		}
		fresh, err := f.store.ByIno(it.Ino)
		if err != nil {
			return err
		}
		it = fresh
	}

	if !it.RExists || !it.MetaDirty {
		return nil
	}
	if waits, err := saveover.Holds(f.store.Read(), it.Ino); err != nil || waits {
		return err
	}
	return f.sendMeta(ctx, t, it)
}

func (f *Uploads) trashUnconfirmed(ctx context.Context, t *actionqueue.Ticket, it stored.Item) error {
	rf, sent, err := f.existing(ctx, it.ID)
	if errors.Is(err, driveerrors.ErrNotFound) {

		return f.rows.clearCreateTried(it.Ino)
	}
	if err != nil {
		return err
	}

	sent.Trashed = false
	if err := recording(ctx, t, it.Ino, func() error {
		return f.store.Local().MarkCreated(it.Ino, filetree.RemoteOf(rf), sent)
	}); err != nil {
		return err
	}
	fresh, err := f.store.ByIno(it.Ino)
	if err != nil {
		return err
	}
	return f.sendMeta(ctx, t, fresh)
}

func (f *Uploads) createFolder(ctx context.Context, t *actionqueue.Ticket, it stored.Item) error {
	sent := sentByCreate(it, it.Mtime)
	rf, err := f.drive.CreateFolder(ctx, it.ID, sent.Name, sent.Parent, sent.Mtime)
	if errors.Is(err, driveerrors.ErrExists) {

		if rf, sent, err = f.existing(ctx, it.ID); err == nil && rf.MimeType != driveapi.MimeFolder {

			err = fmt.Errorf("the fileId of the folder %q made here holds an item of the type %s in Drive", it.Name, rf.MimeType)
		}
	}
	if err != nil {
		return err
	}
	return recording(ctx, t, it.Ino, func() error {
		return f.store.Local().MarkCreated(it.Ino, filetree.RemoteOf(rf), sent)
	})
}

func newMime(it stored.Item) string { return driveapi.MimeFor(it.Name) }

func (f *base) existing(ctx context.Context, id string) (*driveapi.File, stored.Sent, error) {
	rf, err := f.drive.Get(ctx, id)
	if err != nil {
		return nil, stored.Sent{}, err
	}
	return rf, filetree.SentOf(rf), nil
}

func (f *Uploads) sendMeta(ctx context.Context, t *actionqueue.Ticket, it stored.Item) error {
	it, err := f.followDriveParent(it)
	if err != nil {
		return err
	}
	update := driveapi.MetaUpdate{
		Name:      it.Name,
		OldParent: it.RParent,
		NewParent: it.Parent,
		Trashed:   it.Trashed,
		Modified:  it.Mtime,
	}
	if drivekinds.IsVirtual(it.Parent) || drivekinds.IsVirtual(it.RParent) {

		update.OldParent, update.NewParent = "", ""
	}
	sent := sentByUpdate(update)
	rf, err := f.drive.UpdateMeta(ctx, it.ID, update)
	if err != nil {
		return err
	}
	if err := recording(ctx, t, it.Ino, func() error {
		return f.rows.markMetaSent(it.Ino, filetree.RemoteOf(rf), sent)
	}); err != nil {
		return err
	}
	if sent.Trashed {
		f.dropTrashedContent(it)
	}
	return nil
}

func (f *Uploads) followDriveParent(it stored.Item) (stored.Item, error) {
	if !it.Trashed || it.Parent == it.RParent {
		return it, nil
	}

	err := f.shown.Made(func(v database.Visible) error {
		return conflicts.Rename(v, it, filetree.Key(it.RParent), it.Name, nil)
	})
	if err != nil {
		return it, err
	}
	it.Parent = it.RParent
	return it, nil
}

func (f *Uploads) dropTrashedContent(it stored.Item) {
	if !it.ContentLocal() || f.handles.Opened(it.Ino) {
		return
	}

	now, err := f.store.ByIno(it.Ino)
	if err != nil {
		f.log.Warn("read an item that went to the trash: its content stays on the disk", "id", it.ID, "err", err)
		return
	}
	if now.ContentLocal() {
		return
	}
	if err := f.edits.Keeper.ForgetContent(it.Ino, it.ID); err != nil {
		f.log.Warn("drop the content of an edited file that went to the trash", "id", it.ID, "err", err)
	}
}
