package database

import (
	"database/sql"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func setService(tx db, id string, on bool) error {
	inos, err := subtree(tx, id)
	if err != nil {
		return err
	}
	for _, ino := range inos {
		if _, err := tx.Exec(`UPDATE items SET service = ? WHERE ino = ?`, on, ino); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) HoldsDriveItems(id string) (bool, error) {
	var held bool
	err := s.r.QueryRow(`WITH RECURSIVE down(id) AS (
			SELECT ?
			UNION SELECT items.id FROM items JOIN down ON items.parent = down.id
		) SELECT EXISTS (SELECT 1 FROM items JOIN down ON items.id = down.id WHERE r_exists = 1 OR create_tried = 1)`,
		id).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("items of Drive under %s: %w", id, err)
	}
	return held, nil
}

func subtree(tx db, id string) ([]stored.Ino, error) {
	return inosOf(tx.Query(`WITH RECURSIVE down(id, depth) AS (
			SELECT ?, 0
			UNION SELECT items.id, down.depth + 1 FROM items JOIN down ON items.parent = down.id
		) SELECT items.ino FROM items JOIN down ON items.id = down.id ORDER BY down.depth`, id))
}

func inosOf(rows *sql.Rows, err error) ([]stored.Ino, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var inos []stored.Ino
	for rows.Next() {
		var ino stored.Ino
		if err := rows.Scan(&ino); err != nil {
			return nil, err
		}
		inos = append(inos, ino)
	}
	return inos, rows.Err()
}
