package upload

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func Rebind(s *database.Store, it stored.Item, id string) error {
	return s.InTx("give a fileId", func(tx database.Tx) error {

		type named struct {
			ino  stored.Ino
			name string
		}
		var kept []named
		rows, err := tx.Query(`SELECT ino, shown_as FROM items WHERE parent = ? AND shown_as != ''`, it.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n named
			if err := rows.Scan(&n.ino, &n.name); err != nil {
				rows.Close()
				return err
			}
			kept = append(kept, n)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		for _, q := range []string{
			`UPDATE items SET id = ?1 WHERE id = ?2`,
			`UPDATE items SET parent = ?1 WHERE parent = ?2`,
			`UPDATE upload_sessions SET parent = ?1 WHERE parent = ?2`,
		} {
			if _, err := tx.Exec(q, id, it.ID); err != nil {
				return err
			}
		}
		for _, n := range kept {
			if _, err := tx.Exec(`UPDATE items SET shown_as = ? WHERE ino = ?`, n.name, n.ino); err != nil {
				return err
			}
		}
		if it.Kind != drivekinds.KindFile {
			return nil
		}
		return lostfound.Journal(tx, id, it.ID)
	})
}
