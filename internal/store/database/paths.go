package database

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (p *paths) shownItems(items []stored.Item) ([]stored.Item, error) {
	var failed error
	out := slices.DeleteFunc(items, func(it stored.Item) bool {
		empty, err := p.emptyDrives(it)
		shown, lerr := p.linkShown(it)
		failed = cmp.Or(failed, err, lerr)
		return !shown || empty
	})
	return out, failed
}

func (p *paths) siblings(parent, dname string) ([]stored.Item, error) {
	rows, err := p.q.Query(siblingsNamed, parent, dname)
	if err != nil {
		return nil, fmt.Errorf("siblings: %w", err)
	}
	out, err := scanItems(rows)
	if err != nil {
		return nil, fmt.Errorf("siblings: %w", err)
	}
	return p.shownItems(out)
}

func (p *paths) nameOf(it stored.Item) (string, error) {
	var name string
	err := p.q.QueryRow(`SELECT shown_as FROM items WHERE ino = ?`, it.Ino).Scan(&name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("name of %s: %w", it.ID, err)
	}
	return name, nil
}

func (s *Store) LastPath(id string) (string, error) {
	var parts []string
	for depth := 0; id != drivekinds.TopID && id != "" && depth < drivekinds.WalkDepth; depth++ {
		it, err := s.ByID(id)
		if errors.Is(err, ErrNotFound) {
			break
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, it.FullName())
		id = it.Parent
	}
	slices.Reverse(parts)
	return strings.Join(parts, "/"), nil
}

func (s *Store) SiblingNames(parent, base string) ([]string, error) {
	sibs, err := pathsOf(s).siblings(parent, base)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(sibs))
	for i, sib := range sibs {
		out[i] = sib.ShownAs
	}
	return out, nil
}

var siblingsNamed = `SELECT ` + itemCols + ` FROM items
	WHERE parent = ? AND dname = ? AND shown_as != '' AND ` + shown

func (s *Store) Children(parent string) ([]stored.Entry, error) {
	if entries, ok := s.Listed.Entries(parent); ok {
		return entries, nil
	}
	return readChildren(s, parent)
}

func readChildren(s *Store, parent string) ([]stored.Entry, error) {

	at, keeps := s.Listed.Now()
	tx, err := s.r.Begin()
	if err != nil {
		return nil, fmt.Errorf("children: %w", err)
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT `+itemCols+` FROM items
		WHERE parent = ? AND shown_as != '' AND `+shown+`
		ORDER BY shown_as`, parent)
	if err != nil {
		return nil, fmt.Errorf("children: %w", err)
	}
	all, err := scanItems(rows)
	if err != nil {
		return nil, fmt.Errorf("children: %w", err)
	}
	if err := s.hook(stepBetweenReads, stored.Item{}); err != nil {
		return nil, fmt.Errorf("children: %w", err)
	}
	p := pathsOver(tx)
	if slices.ContainsFunc(all, func(it stored.Item) bool { return it.Kind == drivekinds.KindShortcut }) {
		if err := p.learnFolder(parent, all); err != nil {
			return nil, err
		}
	}
	if all, err = p.shownItems(all); err != nil {
		return nil, err
	}
	entries, err := p.entries(all)
	if err == nil && keeps {
		dir, _ := p.item(parent)
		s.Listed.Keep(at, dir, entries)
	}
	return entries, err
}

func (p *paths) entries(all []stored.Item) ([]stored.Entry, error) {
	out := make([]stored.Entry, len(all))
	for i, it := range all {
		out[i] = stored.Entry{Item: it, Display: it.ShownAs}
		if it.Kind == drivekinds.KindShortcut {

			link, err := p.link(it)
			if err = unshown(err); err != nil {
				return nil, err
			}
			out[i].Link = link
		}
	}
	return out, nil
}

func (s *Store) Lookup(parent, name string) (stored.Item, error) {
	if it, ok, known := s.Listed.Child(parent, name); known && !ok {
		return stored.Item{}, ErrNotFound
	} else if known {
		return it, nil
	}
	return pathsOf(s).lookup(parent, name)
}

func (r snapshot) Child(ino stored.Ino, name string) (dir, it stored.Item, err error) {
	dir, _, err = scanItem(r.QueryRow(`SELECT `+itemCols+` FROM items WHERE ino = ?`, ino))
	if errors.Is(err, sql.ErrNoRows) {
		return stored.Item{}, it, ErrNotFound
	}
	if err == nil {
		err = r.s.hook(stepRead, dir)
	}
	if err != nil {
		return stored.Item{}, it, err
	}
	it, err = r.p.lookup(dir.ID, name)
	return dir, it, err
}

func (p *paths) lookup(parent, name string) (stored.Item, error) {
	if name == "" {
		return stored.Item{}, ErrNotFound
	}

	rows, err := p.q.Query(`SELECT `+itemCols+` FROM items WHERE parent = ? AND shown_as = CAST(? AS TEXT) AND `+shown,
		parent, name)
	if err != nil {
		return stored.Item{}, fmt.Errorf("lookup: %w", err)
	}
	found, err := scanItems(rows)
	if err != nil {
		return stored.Item{}, fmt.Errorf("lookup: %w", err)
	}
	if found, err = p.shownItems(found); err != nil {
		return stored.Item{}, err
	}
	if len(found) > 0 {
		return found[0], nil
	}
	return stored.Item{}, ErrNotFound
}

func ItemsWhere(q DB, cond string, args ...any) ([]stored.Item, error) {
	rows, err := q.Query(`SELECT `+itemCols+` FROM items WHERE `+cond, args...)
	if err != nil {
		return nil, err
	}
	return scanItems(rows)
}

func scanItems(rows *sql.Rows) ([]stored.Item, error) {
	defer rows.Close()
	var out []stored.Item
	for rows.Next() {
		it, _, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) Path(id string) (string, error) { return pathsOf(s).of(id) }

func (s *Store) Link(it stored.Item) (string, error) { return pathsOf(s).link(it) }

func (s *Store) ShownNameOf(it stored.Item) (string, error) { return pathsOf(s).nameOf(it) }
