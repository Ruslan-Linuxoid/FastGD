package database

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type paths struct {
	q db

	drives, drivesRead bool

	items map[string]*stored.Item

	checked map[string]error

	at map[string]string
}

func pathsOf(s *Store) *paths { return pathsOver(s.r) }

func pathsOver(q db) *paths {
	return &paths{q: q, items: map[string]*stored.Item{}, checked: map[string]error{}, at: map[string]string{}}
}

func chains(seed string) string {
	return `WITH RECURSIVE up(id) AS (` + seed + `
		UNION SELECT i.parent FROM items i JOIN up ON i.id = up.id WHERE i.parent != '')
	SELECT ` + itemCols + ` FROM items t WHERE t.id IN (SELECT id FROM up)`
}

var (
	chainOfOne = chains(`SELECT ?`)

	chainsOfFolder = chains(`SELECT ?1 UNION SELECT target FROM items WHERE parent = ?1 AND kind = CAST(?2 AS INTEGER)`)
)

func (p *paths) learn(query string, args ...any) error {
	rows, err := p.q.Query(query, args...)
	if err != nil {
		return fmt.Errorf("paths: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		it, _, err := scanItem(rows)
		if err != nil {
			return fmt.Errorf("paths: %w", err)
		}
		p.items[it.ID] = &it
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("paths: %w", err)
	}
	return nil
}

func (p *paths) learnFolder(parent string, children []stored.Item) error {
	if err := p.learn(chainsOfFolder, parent, drivekinds.KindShortcut); err != nil {
		return err
	}
	for _, it := range children {
		if _, ok := p.items[it.ShortcutTarget]; it.Kind == drivekinds.KindShortcut && !ok {
			p.items[it.ShortcutTarget] = nil
		}
	}
	return nil
}

func (p *paths) item(id string) (*stored.Item, error) {
	if _, ok := p.items[id]; !ok {
		p.items[id] = nil
		if err := p.learn(chainOfOne, id); err != nil {
			delete(p.items, id)
			return nil, err
		}
	}
	if pl := p.items[id]; pl != nil {
		return pl, nil
	}
	return nil, ErrNotFound
}

func (p *paths) rootID() (string, error) { return drivekinds.TopID, nil }

func (p *paths) hasDrives() (bool, error) {
	if !p.drivesRead {
		err := p.q.QueryRow(`SELECT EXISTS (SELECT 1 FROM items WHERE parent = ? AND trashed = 0)`,
			drivekinds.SharedDrivesID).
			Scan(&p.drives)
		if err != nil {
			return false, fmt.Errorf("shared drives: %w", err)
		}
		p.drivesRead = true
	}
	return p.drives, nil
}

func (p *paths) emptyDrives(it stored.Item) (bool, error) {
	if it.ID != drivekinds.SharedDrivesID {
		return false, nil
	}
	has, err := p.hasDrives()
	return !has, err
}

func (p *paths) visible(id string) error {
	root, err := p.rootID()
	if err != nil || id == root {
		return err
	}
	if err, ok := p.checked[id]; ok {
		return err
	}

	p.checked[id] = fmt.Errorf("%w at %s", errParentLoop, id)
	err = p.climb(id)
	p.checked[id] = err
	return err
}

func (p *paths) climb(id string) error {
	it, err := p.item(id)
	if err != nil {
		return err
	}
	if why := it.HiddenItself(); why != "" {
		return fmt.Errorf("%w: %s", ErrNotShown, it.Telling(why))
	}
	if shown, err := p.linkShown(*it); err != nil || !shown {
		return cmp.Or(err, fmt.Errorf("%w: %s", ErrNotShown, it.Telling("is a shortcut the mount does not show")))
	}
	if empty, err := p.emptyDrives(*it); err != nil || empty {
		return cmp.Or(err, fmt.Errorf("%w: %s", ErrNotShown, it.Telling("is Shared drives with no shared drive")))
	}
	if err := p.visible(it.Parent); !errors.Is(err, ErrNotFound) {
		return err
	}
	return fmt.Errorf("%w: %s", ErrNotShown, it.Telling("lies in folder "+it.Parent+", which has no row"))
}

func (p *paths) linkShown(it stored.Item) (bool, error) {
	if it.Kind != drivekinds.KindShortcut {
		return true, nil
	}
	target, err := p.item(it.ShortcutTarget)
	if err != nil {
		return false, unless(err, ErrNotFound)
	}
	var failed error
	shown := drivekinds.LinkShown(target.Kind, func() bool {
		err := p.visible(target.ID)
		failed = cmp.Or(failed, unshown(err))
		return err == nil
	}, func() bool {
		in, err := p.within(it.Parent, target.ID)
		failed = cmp.Or(failed, err)
		return in
	})
	return shown && failed == nil, failed
}

func (p *paths) within(id, above string) (bool, error) {
	for depth := 0; id != "" && depth < drivekinds.WalkDepth; depth++ {
		if id == above {
			return true, nil
		}
		it, err := p.item(id)
		if err != nil {
			return false, unless(err, ErrNotFound)
		}
		id = it.Parent
	}
	return false, nil
}

var errParentLoop = errors.New("parent loop")

func unshown(err error) error { return unless(err, ErrNotFound, ErrNotShown, errParentLoop) }

func unless(err error, ok ...error) error {
	for _, o := range ok {
		if errors.Is(err, o) {
			return nil
		}
	}
	return err
}

func (p *paths) of(id string) (string, error) {
	if err := p.visible(id); err != nil || id == drivekinds.TopID {
		return "", err
	}
	if at, ok := p.at[id]; ok {
		return at, nil
	}
	it := p.items[id]
	at := it.ShownAs
	if at == "" {
		return "", fmt.Errorf("%w: %s", ErrNotShown, it.Telling("has no name shown"))
	}
	dir, err := p.of(it.Parent)
	if err != nil {
		return "", err
	}
	if dir != "" {
		at = dir + "/" + at
	}
	p.at[id] = at
	return at, nil
}

func (p *paths) link(it stored.Item) (string, error) {
	dir, err := p.of(it.Parent)
	if err != nil {
		return "", err
	}
	target, err := p.of(it.ShortcutTarget)
	if err != nil {
		return "", err
	}
	return filepath.Rel("/"+dir, "/"+target)
}
