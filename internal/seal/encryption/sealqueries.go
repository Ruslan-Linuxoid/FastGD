package encryption

import (
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"strconv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
)

type Notes struct {
	Left int

	CannotSeal []string

	SealedOutside []string

	DriveSealed bool

	Times [3]time.Time
	IDs   [3]string
}

func ReadNotes(q database.DB) (Notes, error) {
	var n Notes
	left, err := statekeys.Value(q, statekeys.SealLeft)
	if err != nil {
		return n, fmt.Errorf("status: %w", err)
	}
	n.Left, _ = strconv.Atoi(left)
	if n.CannotSeal, err = readCannotSeal(q); err != nil {
		return n, err
	}
	if n.SealedOutside, err = sealedOutside(q); err != nil {
		return n, err
	}
	root, err := statekeys.ReadRoot(q)
	if err != nil {
		return n, fmt.Errorf("status: %w", err)
	}
	if err := q.QueryRow(`SELECT EXISTS (SELECT 1 FROM items WHERE sealed_folder = 1 AND id = ?)`,
		root).Scan(&n.DriveSealed); err != nil {
		return n, fmt.Errorf("status: %w", err)
	}
	for i, key := range []statekeys.Key{statekeys.SealRefused, statekeys.SealUnmarked, statekeys.SealInside} {
		v, err := statekeys.Value(q, key)
		if err != nil {
			return n, fmt.Errorf("status: %w", err)
		}
		if at, id, ok := stamps.Parse(v); ok {
			n.IDs[i], n.Times[i] = id, at
		}
	}
	return n, nil
}

func openBelow(q database.DB, id string) (int, error) {
	var n int
	err := q.QueryRow(`WITH RECURSIVE down(id, n) AS (
			SELECT ?, 0
			UNION ALL SELECT items.id, down.n + 1 FROM items JOIN down ON items.parent = down.id
				WHERE down.n < ?
		) SELECT count(*) FROM (SELECT 1 FROM items JOIN down ON items.id = down.id
			WHERE down.n > 0 AND items.kind = CAST(? AS INTEGER) AND items.seal_size = 0 AND items.trashed = 0
				AND items.service = 0 AND items.lost = 0 LIMIT 1)`,
		id, drivekinds.WalkDepth, drivekinds.KindFile).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("open below %s: %w", id, err)
	}
	return n, nil
}

func sealedFolders(q database.DB) ([]string, error) {
	ids, err := idsOf(q, `SELECT id FROM items WHERE sealed_folder = 1 ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("the folders marked to seal: %w", err)
	}
	return ids, nil
}

func setSealedFolder(s *database.Store, id string, on bool) error {
	var was bool
	if err := s.Read().QueryRow(`SELECT sealed_folder FROM items WHERE id = ?`, id).Scan(&was); err == nil && was == on {
		return nil
	}
	return s.InTx("mark to seal "+id, func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET sealed_folder = ? WHERE id = ?`, on, id)
		return err
	})
}

const namedSealedOutside = 21

func sealedOutside(q database.DB) ([]string, error) {
	return idsOf(q, `WITH RECURSIVE marked(id, n) AS (
			SELECT id, 0 FROM items WHERE sealed_folder = 1 AND shared = 0 AND not_mine = 0
			UNION ALL SELECT items.id, marked.n + 1 FROM items JOIN marked ON items.parent = marked.id
				WHERE marked.n < ? AND items.kind = CAST(? AS INTEGER) AND items.shared = 0 AND items.not_mine = 0
		) SELECT id FROM items WHERE seal_size > 0 AND trashed = 0 AND r_exists = 1
			AND shared = 0 AND not_mine = 0
			AND parent NOT IN (SELECT id FROM marked) ORDER BY id LIMIT ?`,
		drivekinds.WalkDepth, drivekinds.KindDir, namedSealedOutside)
}

func idsOf(q database.DB, query string, args ...any) ([]string, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
