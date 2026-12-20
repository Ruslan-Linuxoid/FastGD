package database

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/shownnames"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type unnamed struct {
	shownnames.Candidate

	ino           stored.Ino
	parent, dname string

	lost bool
}

func unnamedItems(tx txn) (all []unnamed, links []stored.Item, err error) {

	rows, err := tx.Query(`SELECT `+itemCols+` FROM items
		WHERE shown_as = '' AND `+shown+` AND parent != ''
		AND (kind != CAST(?1 AS INTEGER) OR EXISTS (SELECT 1 FROM items t
			WHERE t.id = items.target AND t.trashed = 0 AND t.kind != CAST(?1 AS INTEGER)))
		`, drivekinds.KindShortcut)
	if err != nil {
		return nil, nil, fmt.Errorf("name the shown: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		it, dname, err := scanItem(rows)
		if err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("name the shown: %w", err)
		}
		if it.Kind == drivekinds.KindShortcut {
			links = append(links, it)
		}
		all = append(all, unnamed{shownnames.Candidate{Made: it.Ctime, ID: it.ID}, it.Ino, it.Parent, dname,
			it.Lost && it.Kind == drivekinds.KindDir && it.Name == drivekinds.LostName})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, nil, fmt.Errorf("name the shown: %w", err)
	}
	slices.SortFunc(all, func(a, b unnamed) int { return shownnames.Before(a.Candidate, b.Candidate) })
	return all, links, nil
}

type namer struct {
	tx txn
	p  *paths

	rest []unnamed
}

func (n *namer) shownOnly(all []unnamed, links []stored.Item, root string) ([]unnamed, error) {
	for i := range all {
		all[i].lost = all[i].lost && all[i].parent == root
	}
	if len(links) == 0 {
		return all, nil
	}
	hidden := map[stored.Ino]bool{}
	for _, l := range links {
		shown, err := n.p.linkShown(l)
		if err != nil {
			return nil, err
		}
		hidden[l.Ino] = !shown
	}
	return slices.DeleteFunc(all, func(u unnamed) bool { return hidden[u.ino] }), nil
}

func (n *namer) givePlain(all []unnamed) error {
	for _, u := range all {
		if shownnames.Plain(u.dname) {
			took, err := n.take(u, u.dname)
			if err != nil {
				return err
			}
			if took {
				continue
			}
		}
		n.rest = append(n.rest, u)
	}
	return nil
}

func (n *namer) giveNumbered() error {
	type group struct{ parent, dname string }
	last := map[group]int{}
	for _, u := range n.rest {
		g := group{u.parent, u.dname}
		for k, name := range shownnames.NumberedAfter(u.dname, last[g]) {
			took, err := n.take(u, name)
			if err != nil {
				return err
			}
			if took {
				last[g] = k
				break
			}
		}
	}
	return nil
}

func (n *namer) take(u unnamed, name string) (bool, error) {
	holder, held, err := scanItem(n.tx.QueryRow(`SELECT `+itemCols+`
		FROM items WHERE parent = ? AND shown_as = CAST(? AS TEXT)`,
		u.parent, name))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("name the shown: %w", err)
	}
	if err == nil {
		if freed, err := n.takeFrom(u, holder, held); err != nil || !freed {
			return false, err
		}
	}
	if _, err := n.tx.Exec(`UPDATE items SET shown_as = ? WHERE ino = ?`, name, u.ino); err != nil {
		return false, fmt.Errorf("name the shown: %w", err)
	}
	return true, nil
}

func (n *namer) takeFrom(u unnamed, holder stored.Item, held string) (bool, error) {
	shown, err := n.p.linkShown(holder)
	if err != nil {
		return false, err
	}
	hidden := holder.Kind == drivekinds.KindShortcut && !shown
	if !shownnames.Yields(hidden, u.lost) {
		return false, nil
	}
	if _, err := n.tx.Exec(`UPDATE items SET shown_as = '' WHERE ino = ?`, holder.Ino); err != nil {
		return false, fmt.Errorf("name the shown: %w", err)
	}
	if !hidden {
		n.rest = append(n.rest, unnamed{ino: holder.Ino, parent: holder.Parent, dname: held})
	}
	return true, nil
}
