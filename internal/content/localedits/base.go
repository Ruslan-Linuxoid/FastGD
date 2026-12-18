package localedits

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/workcopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type drive interface {
	Get(ctx context.Context, id string) (*driveapi.File, error)
	KeepRevision(ctx context.Context, id, rev string, keep bool) error
	StreamRevision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error
}

var ErrBaseLost = errors.New("the Drive version the change is based on cannot be fetched any more")

func (m *Bases) fetchAll(ctx context.Context, ino stored.Ino) error {

	ctx = driveapi.Promptly(ctx)
	it, ok, err := m.basedItem(ino)
	if !ok {
		return err
	}

	release, err := m.holdBasing(ctx, m.keeper.State(it))
	if err != nil {
		return err
	}
	defer release()
	if it, ok, err = m.basedItem(ino); !ok {
		return err
	}
	l := Local{Ino: it.Ino, ID: it.ID}
	lacks, err := m.LacksBase(ctx, l)
	if err != nil {
		return err
	}
	if !lacks {

		return m.unkeep(ctx, it)
	}
	it, done, err := m.fetchFromFile(ctx, it, l)
	if done {
		return err
	}
	return m.fetchRevision(ctx, it, l)
}

func (m *Bases) basedItem(ino stored.Ino) (stored.Item, bool, error) {
	it, err := m.opt.Store.ByIno(ino)
	if err != nil || !it.Dirty || it.Base == 0 {
		return it, false, err
	}
	return it, true, nil
}

func (m *Bases) holdBasing(ctx context.Context, st *editstate.State) (func(), error) {
	select {
	case st.Basing <- struct{}{}:
		return func() { <-st.Basing }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (m *Bases) fetchFromFile(ctx context.Context, it stored.Item, l Local) (stored.Item, bool, error) {
	rf, err := m.opt.Drive.Get(ctx, it.ID)
	if err != nil && !errors.Is(err, driveerrors.ErrNotFound) {
		return it, true, err
	}
	if err == nil && rf.MD5 == it.MD5 {
		if it.Rev != rf.HeadRevision {

			if err := editstate.SetRev(m.opt.Store, it.Ino, rf.HeadRevision); err != nil {
				return it, true, err
			}
			it.Rev = rf.HeadRevision
		}
		l.SameBase, l.MD5 = true, it.MD5
		if err := m.work.FillLocal(ctx, l); !errors.Is(err, workcopy.ErrBaseGone) {
			return it, true, err
		}
	}
	return it, false, nil
}

func (m *Bases) WithBase(ctx context.Context, ino stored.Ino, op func() error) error {
	err := op()
	if !errors.Is(err, workcopy.ErrBaseGone) {
		return err
	}
	if err := m.fetchAll(ctx, ino); err != nil {
		return err
	}
	return op()
}

func (m *Bases) fetchRevision(ctx context.Context, it stored.Item, l Local) error {
	if it.Rev == "" {
		return fmt.Errorf("%w: Drive did not tell its revision", ErrBaseLost)
	}
	lost := func(err error) error {
		switch {
		case errors.Is(err, driveerrors.ErrNoRevision):
			return fmt.Errorf("%w: Drive deleted revision %s", ErrBaseLost, it.Rev)
		case errors.Is(err, driveerrors.ErrNotFound):
			return fmt.Errorf("%w: Drive holds the file no more", ErrBaseLost)
		}
		return err
	}
	l.Rev = it.Rev
	if err := m.work.FillLocal(ctx, l); err != nil {
		return lost(err)
	}
	m.opt.Log.Info("fetched the rest of a changed file's Drive version from its revision", "id", it.ID, "name", it.Name,
		"revision", it.Rev)
	return m.unkeep(ctx, it)
}

func (m *Bases) UnkeepIdle(ctx context.Context) {
	kept, err := m.opt.Store.KeptRevisions()
	if err != nil {
		m.opt.Log.Warn("list the revisions marked Keep Forever", "err", err)
		return
	}
	for id := range kept {
		it, err := m.opt.Store.ByID(id)
		switch {
		case errors.Is(err, database.ErrNotFound):
			it = stored.Item{ID: id}
		case err != nil:
			m.opt.Log.Warn("read a file whose revision is marked Keep Forever", "id", id, "err", err)
			continue
		case it.Dirty && it.Base != 0:

			continue
		}
		if err := m.unkeep(ctx, it); err != nil && ctx.Err() == nil {
			m.opt.Log.Warn("remove the mark Keep Forever of a file that needs it no more", "id", id, "err", err)
		}
	}
}

func (m *Bases) unkeep(ctx context.Context, it stored.Item) error {
	rev, err := m.opt.Store.KeptRevision(it.ID)
	if err != nil || rev == "" {
		return err
	}
	t, err := m.opt.Queue.Acquire(ctx, false, actionqueue.Purge, actionqueue.Subtree(it.ID))
	if err != nil {
		return err
	}
	defer t.Done()
	return m.dropKeep(ctx, it, rev)
}

func (m *Bases) dropKeep(ctx context.Context, it stored.Item, rev string) error {
	err := m.opt.Drive.KeepRevision(ctx, it.ID, rev, false)
	if errors.Is(err, driveerrors.ErrReadOnly) {

		return nil
	}
	if err != nil && (driveerrors.Passing(err) || driveerrors.IsLoginExpired(err) || ctx.Err() != nil) {
		return err
	}
	if err != nil && !errors.Is(err, driveerrors.ErrNoRevision) && !errors.Is(err, driveerrors.ErrNotFound) {
		m.opt.Log.Warn("the revision stays marked Keep Forever in Drive", "id", it.ID, "name", it.Name, "revision", rev,
			"err", err)
	}
	return m.opt.Store.ForgetKeptRevision(it.ID)
}

func (m *Bases) FillBase(ctx context.Context, it stored.Item) error {
	if it.Base == 0 {
		return nil
	}
	if err := m.fetchAll(ctx, it.Ino); err != nil {
		return err
	}
	return m.work.SameBase(ctx, it.ID, it.MD5)
}
