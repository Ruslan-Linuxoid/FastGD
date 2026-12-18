package localedits

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (m *Changes) Create(v database.Visible, made stored.Item, parent stored.Ino,
	idle time.Duration,
) (stored.Item, error) {
	if made.Kind == drivekinds.KindFile {
		made.UploadAfter = m.opt.Clock.Now().Add(idle)
	}
	for {
		p, err := m.opt.Store.ByIno(parent)
		if err != nil {
			return stored.Item{}, err
		}
		it, moved, err := m.createIn(v, made, parent, p.ID)
		if !moved {
			return it, err
		}
	}
}

func (m *Changes) createIn(v database.Visible, made stored.Item, parent stored.Ino,
	id string,
) (stored.Item, bool, error) {
	chain, err := filetree.Chain(m.opt.Store, id)
	if err != nil {
		return stored.Item{}, false, err
	}
	t, err := m.opt.Queue.Acquire(context.Background(), true, actionqueue.Name, actionqueue.Subtree(chain...))
	if err != nil {
		return stored.Item{}, false, err
	}
	defer t.Done()
	var it stored.Item
	moved := false
	err = filetree.Change(v, "create", func(o filetree.Ops) error {
		p, err := o.Tx().ByIno(parent)
		switch {
		case err != nil:
			return err
		case p.ID != id:
			moved = true
			return nil
		case p.Trashed:
			return database.ErrNotFound
		}
		made.Parent = p.ID
		it, err = o.Create(made)
		return err
	})
	return it, moved, err
}

func (m *Changes) DropClean(old stored.Item, changed func(now stored.Item) bool) (bool, error) {
	return dropCached(m.opt.Store, old, m.opt.Disk.Invalidate, func(now stored.Item) bool {
		return now.ContentLocal() || !changed(now)
	})
}

func (m *Changes) RemoveClean(old stored.Item) error {
	_, err := dropCached(m.opt.Store, old, m.opt.Disk.Remove, stored.Item.AheadOfDrive)
	return err
}

func dropCached(store records, old stored.Item, drop func(stored.Ino, string) error,
	keep func(now stored.Item) bool,
) (bool, error) {
	now, err := store.ByID(old.ID)
	if errors.Is(err, database.ErrNotFound) || err == nil && keep(now) {
		return false, nil
	}
	if err != nil {

		return false, fmt.Errorf("read the item of %s before its cached content goes: %w", old.ID, err)
	}
	if err := drop(old.Ino, old.ID); err != nil {
		return false, fmt.Errorf("drop cached content of %s: %w", old.ID, err)
	}
	return true, nil
}
