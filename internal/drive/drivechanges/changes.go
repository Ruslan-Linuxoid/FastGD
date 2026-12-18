package drivechanges

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/reseal"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func (f *Changes) PollChanges(ctx context.Context) error {
	err := f.pollChanges(ctx)
	read := true
	if err == nil {
		read, err = f.rereadTree(ctx)
	}
	if err != nil {
		f.seals.PollFailed()
	}
	switch {
	case err == nil && read:
		upload.SignedIn(f.limits, upload.NewRows(f.store), f.log)
	case driveerrors.IsLoginExpired(err):
		f.limits.SignedOut(err)
	case errors.Is(err, ErrIDReused) || errors.Is(err, recovery.ErrUntrusted):
		f.trust.Distrust(err.Error())
	}
	return err
}

func (f *Changes) pollChanges(ctx context.Context) error {
	for {
		again, err := f.pollOnce(ctx)
		if err != nil {
			return err
		}
		if !again {
			break
		}
	}
	if err := f.readRootMark(ctx); err != nil {
		return err
	}
	f.notePoll()
	if f.readOnly {

		return nil
	}

	f.seals.Purge(ctx, f.drive)

	f.ResealSwitched(ctx)
	f.walks.ClaimLeft(ctx, sealsOf{f.seals}, func(ctx context.Context, id string) error {
		return f.SwitchSeal(ctx, id, true)
	})
	return nil
}

func (f *Changes) pollOnce(ctx context.Context) (bool, error) {
	token, ok, err := f.store.GetState(statekeys.ChangesToken)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, errors.New("poll changes: no Changes token in the database")
	}
	gen, err := reseal.MarkGen(f.store)
	if err != nil {
		return false, err
	}
	first, err := reseal.FirstPoll(f.store, f.seals.Ready(), f.fieldsMark, func() error { return f.readRootMark(ctx) })
	if err != nil {
		return false, err
	}
	changes, next, more, err := f.drive.Changes(ctx, token)
	if err != nil {
		return false, err
	}
	if why, ahead := recovery.AheadOfDrive(token, next); ahead {
		return false, fmt.Errorf("%w: %s", recovery.ErrUntrusted, why)
	}
	if len(changes) == 0 && next == token {
		return false, nil
	}
	stale, err := f.applyChanges(ctx, nil, changes, next, &asRead{token: token, gen: gen, marks: first})
	return stale || more, err
}

type asRead struct {
	token string
	gen   string

	marks bool
}

func (f *Changes) applyChanges(
	ctx context.Context, parent *actionqueue.Ticket, changes []driveapi.Change, next string, read *asRead,
) (bool, error) {
	t, err := applying(ctx, f.queue, f.store, parent, changes)
	if err != nil {
		return false, err
	}
	applied, cs, err := f.applyHeld(changes, next, read)
	t.Done()
	if err != nil || cs == nil {
		return cs == nil && err == nil, err
	}
	cs.tellDropped(f.log)
	f.conflicts.ResolveChanged(ctx, applied, cs.renamed, cs.paths)
	f.resealApplied(ctx, applied, read != nil && read.marks)

	f.edits.Keeper.Recount()
	f.log.Debug("applied changes", "count", len(applied))
	return false, nil
}

func applying(
	ctx context.Context, q *actionqueue.Queue, store *database.Store, parent *actionqueue.Ticket,
	changes []driveapi.Change,
) (*actionqueue.Ticket, error) {
	objs := []actionqueue.Object{actionqueue.DriveToken}
	for _, ch := range changes {
		if it, err := store.ByID(ch.FileID); err == nil {
			objs = append(objs, actionqueue.File(uint64(it.Ino)))
		}
	}
	if parent != nil {
		return parent.Child(ctx, actionqueue.Apply, objs...)
	}
	return q.Acquire(ctx, false, actionqueue.Apply, objs...)
}

func (f *Changes) applyHeld(
	changes []driveapi.Change, next string, read *asRead,
) ([]stored.Applied, *changeSet, error) {
	next, stale, err := current(f.store, next, read)
	if err != nil || stale {
		return nil, nil, err
	}

	cs, err := f.takeChanges(changes)
	if err != nil {
		return nil, nil, err
	}
	applied, err := f.shown.Remote(cs.touched, cs.ids, cs.folderMoved, func(v database.Visible) ([]stored.Applied,
		error) {
		return v.ApplyChanges(cs.batch, next, rule{})
	})
	return applied, &cs, err
}

func current(store *database.Store, next string, read *asRead) (string, bool, error) {
	token, _, err := store.GetState(statekeys.ChangesToken)
	if err != nil {
		return "", false, err
	}
	gen, err := reseal.MarkGen(store)
	if err != nil {
		return "", false, err
	}
	if read != nil && (token != read.token || gen != read.gen) {
		return "", true, nil
	}
	return cmp.Or(next, token), false, nil
}

func (f *Changes) takeChanges(changes []driveapi.Change) (changeSet, error) {
	cs := changeSet{
		batch: make([]stored.Change, 0, len(changes)),
		ids:   make([]string, 0, len(changes)),
	}
	rootID, err := statekeys.ReadRoot(f.store.Read())
	if err != nil {
		return cs, err
	}
	for _, ch := range changes {
		if ch.Drive != nil {
			ch = driveRootChange(ch)
		}
		if ch.FileID == rootID {
			f.seals.KeepRootMark(rootID, ch.File)
			continue
		}
		if err := f.takeChange(ch, &cs); err != nil {
			return cs, err
		}
	}
	if f.fault != nil {
		return cs, f.fault(FaultPoll)
	}
	return cs, nil
}

func (f *Changes) readRootMark(ctx context.Context) error {
	rootID, err := statekeys.ReadRoot(f.store.Read())
	if err != nil {
		return err
	}
	gen, err := reseal.MarkGen(f.store)
	if err != nil {
		return err
	}
	rf, err := f.drive.Get(ctx, rootID)
	if err != nil {
		return err
	}
	t, err := f.queue.Acquire(ctx, false, actionqueue.Apply, actionqueue.DriveToken)
	if err != nil {
		return err
	}
	defer t.Done()
	now, err := reseal.MarkGen(f.store)
	if err == nil && now == gen {
		f.seals.KeepRootMark(rootID, rf)
	}
	return err
}
