package filetree

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

func (t Tree) UnsentBelow(id string) (bool, error) {
	var n int
	err := t.s.Read().QueryRow(`WITH RECURSIVE down(id, n) AS (
			SELECT ?, 0
			UNION ALL SELECT items.id, down.n + 1 FROM items JOIN down ON items.parent = down.id
				WHERE down.n < ?
		) SELECT count(*) FROM (SELECT 1 FROM items JOIN down ON items.id = down.id
			WHERE down.n > 0 AND items.service = 0 AND items.lost = 0
				AND (items.dirty = 1 OR items.meta_dirty = 1 OR items.r_exists = 0)
				AND NOT (`+goneUnsent+`)
			LIMIT 1)`, id, drivekinds.WalkDepth).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("unsent below %s: %w", id, err)
	}
	return n > 0, nil
}
