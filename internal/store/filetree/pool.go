package filetree

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

var ErrNoIDs = errors.New("no fileIds left in the pool")

func (t Tree) AddIDs(ids []string) error {
	return t.s.InTx("add ids", func(tx database.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(`INSERT INTO id_pool(id) VALUES (?) ON CONFLICT DO NOTHING`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (t Tree) PoolSize() (int, error) {
	var n int
	if err := t.s.Read().QueryRow(`SELECT count(*) FROM id_pool`).Scan(&n); err != nil {
		return 0, fmt.Errorf("pool size: %w", err)
	}
	return n, nil
}

func takeID(tx database.DB) (string, error) {
	for {
		var id string
		err := tx.QueryRow(`DELETE FROM id_pool WHERE id = (SELECT id FROM id_pool LIMIT 1) RETURNING id`).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNoIDs
		}
		if err != nil {
			return "", err
		}
		var taken bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM items WHERE id = ?)`, id).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return id, nil
		}
	}
}

func (t Tree) DropIDs(taken func(id string) bool) error {
	rows, err := t.s.Read().Query(`SELECT id FROM id_pool`)
	if err != nil {
		return fmt.Errorf("drop ids: %w", err)
	}
	defer rows.Close()
	var drop []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("drop ids: %w", err)
		}
		if taken(id) {
			drop = append(drop, id)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("drop ids: %w", err)
	}
	if len(drop) == 0 {
		return nil
	}
	return t.s.InTx("drop ids", func(tx database.Tx) error {
		for _, id := range drop {
			if _, err := tx.Exec(`DELETE FROM id_pool WHERE id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (t Tree) TakeID() (string, error) {
	var id string
	err := t.s.InTx("take id", func(tx database.Tx) error {
		var err error
		id, err = takeID(tx)
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}
