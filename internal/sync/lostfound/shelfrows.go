package lostfound

import (
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Shelved struct {
	Lost stored.Item

	Dirs []stored.Item

	Note stored.Item
}

func MoveIn(
	v database.Visible, it stored.Item, id string, dirs []string, name string, remote *stored.Item, note *Note,
	now time.Time,
) (Shelved, error) {
	var out Shelved
	err := filetree.Change(v, "shelve "+it.ID, func(o filetree.Ops) error {
		tx := o.Tx()
		parent, made, err := lostFolder(tx, dirs, now)
		if err != nil {
			return err
		}
		out.Dirs = made
		if id == "" {
			id = it.ID
		} else if err := Journal(tx, id, it.ID); err != nil {
			return err
		}
		if err := moveRow(tx, it, id, parent, name); err != nil {
			return err
		}
		if out.Lost, err = tx.Item(id); err != nil {
			return err
		}
		out.Note, err = storeNotes(tx, out.Lost, note, remote, now)
		return err
	})
	if err != nil {
		return Shelved{}, err
	}
	return out, nil
}

func Journal(tx database.Tx, took, had string) error {
	_, err := tx.Exec(`INSERT INTO shelf(took, had) VALUES (?, ?)`, took, had)
	return err
}

func Unfinished(s *database.Store) (map[string]string, error) {
	rows, err := s.Read().Query(`SELECT took, had FROM shelf`)
	if err != nil {
		return nil, fmt.Errorf("journal of moves: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var took, had string
		if err := rows.Scan(&took, &had); err != nil {
			return nil, fmt.Errorf("journal of moves: %w", err)
		}
		out[took] = had
	}
	return out, rows.Err()
}

func Finished(s *database.Store, id string) error {
	return s.InTx("journal of moves", func(tx database.Tx) error {
		_, err := tx.Exec(`DELETE FROM shelf WHERE took = ?`, id)
		return err
	})
}

func moveRow(tx database.Tx, it stored.Item, id, parent, name string) error {
	if err := tx.Shelve(it, id, parent, name); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM upload_sessions WHERE ino = ?`, it.Ino)
	return err
}

func storeNotes(
	tx database.Tx, lost stored.Item, note *Note, remote *stored.Item, now time.Time,
) (stored.Item, error) {
	var kept stored.Item
	if note != nil {
		var err error
		if kept, err = addNote(tx, lost, *note, now); err != nil {
			return stored.Item{}, err
		}
	}
	if remote != nil {
		if err := tx.Upsert(*remote); err != nil {
			return stored.Item{}, err
		}
	}
	return kept, nil
}
