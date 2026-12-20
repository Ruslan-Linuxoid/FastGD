package encryption

import (
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func readCannotSeal(q database.DB) ([]string, error) {
	marked, err := idsOf(q, `SELECT id FROM items WHERE sealed_folder = 1 ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}
	var ids []string
	for _, dir := range marked {
		below, err := mayNotEditBelow(q, dir, false)
		if err != nil {
			return nil, fmt.Errorf("status: %w", err)
		}
		for _, id := range below {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

func mayNotEditBelow(q database.DB, dir string, sealed bool) ([]string, error) {
	ids, err := idsOf(q, `WITH RECURSIVE down(id, n) AS (
			SELECT ?, 0
			UNION ALL SELECT items.id, down.n + 1 FROM items JOIN down ON items.parent = down.id
				WHERE down.n < ? AND items.shared = 0 AND NOT (items.not_mine = 1 AND items.kind = CAST(? AS INTEGER))
		) SELECT items.id FROM items JOIN down ON items.id = down.id
			WHERE down.n > 0 AND items.kind = CAST(? AS INTEGER) AND items.r_exists = 1 AND items.trashed = 0
				AND (items.seal_size > 0) = ? AND items.denied & ? != 0`,
		dir, drivekinds.WalkDepth, drivekinds.KindDir, drivekinds.KindFile, sealed, drivekinds.DenyModify)
	if err != nil {
		return nil, fmt.Errorf("files you may not edit below %s: %w", dir, err)
	}
	return ids, nil
}
