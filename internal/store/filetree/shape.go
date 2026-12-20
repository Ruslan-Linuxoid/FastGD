package filetree

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (t Tree) HasChildren(id string) (bool, error) {
	return Scalar[bool](t.s.Read(), "children of "+id,
		`SELECT EXISTS (SELECT 1 FROM items WHERE parent = ? AND trashed = 0)`, id)
}

func (t Tree) ChildCount(id string, limit int) (int, error) {
	return Scalar[int](t.s.Read(), "children of "+id,
		`SELECT count(*) FROM (SELECT 1 FROM items WHERE parent = ? LIMIT ?)`, id, limit)
}

func (t Tree) Depth(id string, limit int) (int, error) {
	return Scalar[int](t.s.Read(), "depth of "+id, `WITH RECURSIVE up(id, n) AS (
			SELECT ?, 0
			UNION ALL SELECT items.parent, up.n + 1 FROM items JOIN up ON items.id = up.id
				WHERE items.parent != '' AND items.parent NOT LIKE ':%' AND up.n <= ?
		) SELECT max(n) FROM up`, id, limit)
}

func (t Tree) Height(id string, limit int) (int, error) {
	return Scalar[int](t.s.Read(), "height of "+id, heightOf, id, limit)
}

const heightOf = `WITH RECURSIVE down(id, n) AS (
		SELECT ?, 0
		UNION ALL SELECT items.id, down.n + 1 FROM items JOIN down ON items.parent = down.id
			WHERE items.kind = 1 AND down.n <= ?
	) SELECT max(n) FROM down`

func (t Tree) Shortcuts() ([]stored.Item, error) {

	out, err := database.ItemsWhere(t.s.Read(), `target != '' AND kind = CAST(? AS INTEGER)`, drivekinds.KindShortcut)
	if err != nil {
		return nil, fmt.Errorf("shortcuts: %w", err)
	}
	return out, nil
}

const shortcutsTo = `target = CAST(? AS TEXT) AND target != '' AND kind = CAST(? AS INTEGER)`

func (t Tree) ShortcutsTo(id string) ([]stored.Item, error) {
	out, err := database.ItemsWhere(t.s.Read(), shortcutsTo, id, drivekinds.KindShortcut)
	if err != nil {
		return nil, fmt.Errorf("shortcuts to %s: %w", id, err)
	}
	return out, nil
}
