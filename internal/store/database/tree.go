package database

import (
	"fmt"
)

func (s *Store) InDrive() ([]string, error) {
	rows, err := s.r.Query(`SELECT id FROM items WHERE r_exists = 1 AND trashed = 0 AND service = 0`)
	if err != nil {
		return nil, fmt.Errorf("items in Drive: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("items in Drive: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
