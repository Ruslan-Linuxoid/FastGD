package database

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (s *content) DirtyIDs() ([]string, error) {
	rows, err := s.r.Query(dirtyIDs)
	if err != nil {
		return nil, fmt.Errorf("dirty: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("dirty: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

const dirtyIDs = `SELECT id FROM items WHERE dirty = 1`

func (s *content) Dirty() ([]stored.Item, error) {
	rows, err := s.r.Query(`SELECT ` + itemCols + ` FROM items WHERE dirty = 1`)
	if err != nil {
		return nil, fmt.Errorf("dirty: %w", err)
	}
	out, err := scanItems(rows)
	if err != nil {
		return nil, fmt.Errorf("dirty: %w", err)
	}
	return out, nil
}
