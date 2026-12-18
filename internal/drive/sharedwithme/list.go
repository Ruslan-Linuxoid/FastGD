package sharedwithme

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/shownnames"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type List struct {
	mu      sync.Mutex
	changes int64
	seen    int64
	places  map[string]bool
	made    bool
	entries []stored.Item

	kept int
}

func Open(s *database.Store) (*List, error) {
	l := &List{kept: placesKept}
	return l, l.count(s)
}

func (l *List) Children(s *database.Store) ([]stored.Entry, error) {
	r, err := database.ReadSnapshot(s, "shared with me")
	if err != nil {
		return nil, err
	}
	defer r.Rollback()
	return sharedChildren(l, r)
}

func (l *List) Lookup(s *database.Store, name string) (stored.Item, error) {
	if name == "" {
		return stored.Item{}, database.ErrNotFound
	}
	r, err := database.ReadSnapshot(s, "shared with me")
	if err != nil {
		return stored.Item{}, err
	}
	defer r.Rollback()
	return sharedLookup(l, r, name)
}

func (l *List) count(s *database.Store) error {
	return s.InTx("count the changes of Shared with me", func(tx database.Tx) error {
		_, err := tx.Exec(sharedTriggers(l.kept))
		return err
	})
}

func sharedItems(l *List, r database.Snapshot) ([]stored.Item, error) {
	changes, err := sharedChanges(r)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if kept, err := l.isKept(r, changes); err != nil || kept {
		return l.entries, err
	}
	seen, err := placesLast(r)
	if err != nil {
		return nil, err
	}
	all, err := database.ItemsWhere(r, r.ShownWhere()+`
		AND (parent = ? AND shown_as != '' OR shared = 1 AND parent != ?) ORDER BY ctime, id`,
		drivekinds.SharedWithMeID, drivekinds.SharedWithMeID)
	if err != nil {
		return nil, fmt.Errorf("shared with me: %w", err)
	}
	entries, err := secondNames(r, all)
	if err != nil {
		return nil, err
	}
	l.changes, l.seen, l.places = changes, seen, placesAbove(r, all)
	l.made, l.entries = true, entries
	return entries, nil
}

func (l *List) isKept(r database.DB, changes int64) (bool, error) {
	if !l.made || changes < 0 || l.changes != changes {
		return false, nil
	}
	return l.placesKept(r)
}

func (l *List) placesKept(r database.DB) (bool, error) {
	ids, last, whole, err := placesSince(r, l.seen)
	if err != nil || !whole {
		return false, err
	}
	for _, id := range ids {
		if l.places[id] {
			return false, nil
		}
	}
	l.seen = last
	return true, nil
}

func placesAbove(r database.Snapshot, all []stored.Item) map[string]bool {
	out := map[string]bool{}
	up := func(id string) {
		for depth := 0; id != "" && !out[id] && depth < drivekinds.WalkDepth; depth++ {
			out[id] = true
			it, err := r.Item(id)
			if err != nil {
				return
			}
			id = it.Parent
		}
	}
	for _, it := range all {
		up(it.Parent)
		if it.Kind == drivekinds.KindShortcut {
			up(it.ShortcutTarget)
		}
	}
	return out
}

func secondNames(r database.Snapshot, all []stored.Item) ([]stored.Item, error) {
	var out, second []stored.Item
	taken := map[string]bool{}
	all, err := r.ShownItems(all)
	if err != nil {
		return nil, err
	}
	for _, it := range all {
		if it.Parent == drivekinds.SharedWithMeID {
			out = append(out, it)
			taken[r.ShownAs(it)] = true
			continue
		}
		shown, err := shownElsewhere(r, it)
		if err != nil {
			return nil, err
		}
		if shown {
			second = append(second, it)
		}
	}
	out = append(out, giveSecondNames(r, second, taken)...)
	slices.SortFunc(out, func(a, b stored.Item) int {
		switch {
		case r.ShownAs(a) < r.ShownAs(b):
			return -1
		case r.ShownAs(a) > r.ShownAs(b):
			return 1
		}
		return 0
	})
	return out, nil
}

func shownElsewhere(r database.Snapshot, it stored.Item) (bool, error) {
	err := r.Visible(it.ID)
	switch {
	case err == nil:
		return true, nil
	case !errors.Is(err, database.ErrNotShown):
		return false, err
	}
	_, err = r.Item(it.Parent)
	if errors.Is(err, database.ErrNotFound) {
		return true, nil
	}
	return false, err
}

func sharedChildren(l *List, r database.Snapshot) ([]stored.Entry, error) {
	items, err := sharedItems(l, r)
	if err != nil {
		return nil, err
	}
	now, err := database.ItemsWhere(r, `shared = 1 OR parent = ?`,
		drivekinds.SharedWithMeID)
	if err != nil {
		return nil, fmt.Errorf("shared with me: %w", err)
	}
	byID := make(map[string]stored.Item, len(now))
	for _, it := range now {
		byID[it.ID] = it
	}
	fresh := make([]stored.Item, 0, len(items))
	for _, it := range items {
		if row, ok := byID[it.ID]; ok {
			fresh = append(fresh, r.Named(row, r.ShownAs(it)))
		}
	}
	return r.Entries(fresh)
}

func sharedLookup(l *List, r database.Snapshot, name string) (stored.Item, error) {
	items, err := sharedItems(l, r)
	if err != nil {
		return stored.Item{}, err
	}
	for _, it := range items {
		if r.ShownAs(it) != name {
			continue
		}
		row, err := database.ItemsWhere(r, `id = ?`, it.ID)
		switch {
		case err != nil:
			return stored.Item{}, fmt.Errorf("shared with me: %w", err)
		case len(row) == 0:
			return stored.Item{}, fmt.Errorf("shared with me: %w", sql.ErrNoRows)
		}
		return r.Named(row[0], name), nil
	}
	return stored.Item{}, database.ErrNotFound
}

func giveSecondNames(r database.Snapshot, second []stored.Item, taken map[string]bool) []stored.Item {
	for i, it := range second {
		name := it.GroupName()
		for n := 1; !shownnames.Plain(name) || taken[name]; n++ {
			name = shownnames.Numbered(it.GroupName(), n)
		}
		taken[name] = true
		second[i] = r.Named(it, name)
	}
	return second
}
