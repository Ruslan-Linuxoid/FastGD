package lostfound

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Note struct {
	ID, Name string
	Size     int64
}

func addNote(tx database.Tx, of stored.Item, n Note, now time.Time) (stored.Item, error) {
	it := stored.Item{Name: n.Name, Mime: "text/plain"}
	_, err := tx.Exec(`INSERT INTO items(id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, ctime,`+
		` r_exists, dirty, lost, note_for)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, '', 0, ?, ?, 0, 1, 1, ?)`,
		n.ID, drivekinds.KindFile, it.Mime, it.Name, of.Parent, it.GroupName(), n.Size, stamps.Nanos(now), stamps.Nanos(now),
		of.Ino)
	if err != nil {
		return stored.Item{}, err
	}
	return tx.Item(n.ID)
}

func ForgetNotes(o filetree.Ops, inos ...stored.Ino) error {
	set, err := json.Marshal(inos)
	if err != nil {
		return err
	}
	tx := o.Tx()
	went, err := trashNotes(tx, string(set))
	if err != nil {
		return err
	}
	for _, e := range went {
		var above stored.Ino
		if e.name == "" {

			continue
		}
		if err := tx.QueryRow(`SELECT ino FROM items WHERE id = ?`, e.parent).Scan(&above); err == nil {
			o.Went(stored.Gone{Parent: above, Name: e.name})
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

type noteGone struct{ parent, name string }

func trashNotes(tx database.Tx, set string) ([]noteGone, error) {

	rows, err := tx.Query(`UPDATE items SET trashed = 1 WHERE note_for IN (SELECT value FROM json_each(?)) `+
		`AND note_for != 0 AND lost = 1 AND trashed = 0 RETURNING parent, shown_as`, set)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var went []noteGone
	for rows.Next() {
		var e noteGone
		if err := rows.Scan(&e.parent, &e.name); err != nil {
			return nil, err
		}
		went = append(went, e)
	}
	return went, rows.Err()
}

func trashedNotes(s *database.Store) ([]stored.Ino, error) {
	rows, err := s.Read().Query(`SELECT ino FROM items WHERE note_for != 0 AND trashed = 1`)
	if err != nil {
		return nil, fmt.Errorf("trashed notes: %w", err)
	}
	defer rows.Close()
	var out []stored.Ino
	for rows.Next() {
		var ino stored.Ino
		if err := rows.Scan(&ino); err != nil {
			return nil, fmt.Errorf("trashed notes: %w", err)
		}
		out = append(out, ino)
	}
	return out, rows.Err()
}

func DropNotes(s *database.Store, log *slog.Logger, forget func(stored.Ino) bool) {
	for {
		inos, err := trashedNotes(s)
		if err != nil {
			log.Warn("list the notes of Lost and Found to drop", "err", err)
			return
		}
		forgot := false
		for _, ino := range inos {
			forgot = forget(ino) || forgot
		}
		if !forgot {
			return
		}
	}
}
