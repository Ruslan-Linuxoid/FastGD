package drivechanges

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

func (f *Changes) InitialLoad(ctx context.Context) error {
	ctx = driveapi.InBackground(ctx)
	start := f.clock.Now()
	rootID, err := f.startLoad(ctx, start)
	if err != nil {
		return err
	}
	n := 0
	err = f.drive.ListAll(ctx, func(files []driveapi.File) error {
		items := make([]stored.Item, 0, len(files))
		for _, df := range files {
			if df.ID == rootID {
				continue
			}
			items = append(items, filetree.ItemOf(df, f.log))
		}
		n += len(items)
		return f.store.PutItems(items)
	})
	if err != nil {
		return fmt.Errorf("initial load: %w", err)
	}
	if err := f.loadDrives(ctx); err != nil {
		return fmt.Errorf("initial load: %w", err)
	}
	if err := f.store.SetState(statekeys.Fields, f.fieldsMark); err != nil {
		return err
	}
	if err := f.PollChanges(ctx); err != nil {
		return fmt.Errorf("initial load: %w", err)
	}
	if err := f.store.SetState(statekeys.Loaded, "1"); err != nil {
		return err
	}
	f.log.Info("initial load done", "items", n, "took", f.clock.Now().Sub(start))
	return nil
}

func (f *Changes) startLoad(ctx context.Context, start time.Time) (string, error) {
	if err := f.store.ResetItems(); err != nil {
		return "", err
	}
	rootID, err := f.drive.RootID(ctx)
	if err != nil {
		return "", err
	}
	token, err := f.drive.StartPageToken(ctx)
	if err != nil {
		return "", err
	}
	if err := f.store.SetState(statekeys.RootID, rootID); err != nil {
		return "", err
	}
	if err := f.store.SetState(statekeys.ChangesToken, token); err != nil {
		return "", err
	}
	if err := f.store.SetTop(rootID, start); err != nil {
		return "", err
	}
	return rootID, f.seals.ReadRootMark(ctx, f.drive, rootID)
}

func (f *Changes) RereadTree(ctx context.Context) error {
	_, err := f.rereadTree(ctx)
	return err
}

func (f *Changes) rereadTree(ctx context.Context) (bool, error) {
	read, err := statekeys.ReadWith(f.store.Read(), f.fieldsMark)
	if err != nil || read {
		return read, err
	}
	if err := f.reread(ctx); err != nil {
		if errors.Is(err, ErrIDReused) {
			f.trust.Distrust(err.Error())
			return false, fmt.Errorf("%w: %w", recovery.ErrUntrusted, err)
		}
		if !Tells(ctx, err) {
			return false, err
		}
		f.log.Warn("the tree was read with another set of fields, and is not read anew now: the next poll tries again",
			"err", err)
		return false, nil
	}
	f.log.Info("the tree was read anew from Drive: the set of fields the client asks for is another")
	return true, f.store.SetState(statekeys.Fields, f.fieldsMark)
}

func (f *Changes) reread(ctx context.Context) error {
	t, err := f.queue.Acquire(ctx, false, actionqueue.Apply, actionqueue.DriveToken)
	if err != nil {
		return err
	}
	defer t.Done()

	ctx = driveapi.Promptly(ctx)
	rootID, err := statekeys.ReadRoot(f.store.Read())
	if err != nil {
		return err
	}
	old, _, err := f.store.GetState(statekeys.ChangesToken)
	if err != nil {
		return err
	}
	token, err := f.drive.StartPageToken(ctx)
	if err != nil {
		return err
	}
	listed := map[string]bool{rootID: true}
	if err := errors.Join(f.seals.ReadRootMark(ctx, f.drive, rootID), f.rereadDrives(ctx, t, listed, old)); err != nil {
		return err
	}

	err = f.drive.ListAll(ctx, func(files []driveapi.File) error {
		changes := make([]driveapi.Change, 0, len(files))
		for i := range files {
			listed[files[i].ID] = true
			changes = append(changes, driveapi.Change{FileID: files[i].ID, File: &files[i]})
		}
		_, err := f.applyChanges(ctx, t, changes, old, nil)
		return err
	})
	if err != nil {
		return err
	}
	gone, err := unlisted(f.store, listed)
	if err != nil {
		return err
	}
	_, err = f.applyChanges(ctx, t, gone, token, nil)
	return err
}

func unlisted(store *database.Store, listed map[string]bool) ([]driveapi.Change, error) {
	ids, err := store.InDrive()
	if err != nil {
		return nil, err
	}
	var gone []driveapi.Change
	for _, id := range ids {
		if !listed[id] {
			gone = append(gone, driveapi.Change{FileID: id, Removed: true})
		}
	}
	return gone, nil
}
