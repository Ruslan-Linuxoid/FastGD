package database

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (s *content) CachedPieces() ([]stored.CachedPiece, error) {
	rows, err := s.r.Query(`SELECT p.ino, i.id, p.off, p.len FROM pieces p JOIN items i ON i.ino = p.ino ` +
		`WHERE i.dirty = 0`)
	if err != nil {
		return nil, fmt.Errorf("cached pieces: %w", err)
	}
	defer rows.Close()
	var out []stored.CachedPiece
	for rows.Next() {
		var p stored.CachedPiece
		if err := rows.Scan(&p.Ino, &p.ID, &p.Off, &p.Len); err != nil {
			return nil, fmt.Errorf("cached pieces: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *content) DeletePiece(ino stored.Ino, off int64) error {
	return exec(s.w, "delete piece", `DELETE FROM pieces WHERE ino = ? AND off = ?`, ino, off)
}
