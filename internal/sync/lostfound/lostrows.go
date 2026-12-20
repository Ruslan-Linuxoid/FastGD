package lostfound

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const sqlEmptyUnsent = `r_exists = 0 AND NOT EXISTS (SELECT 1 FROM items c WHERE c.parent = items.id)`

var ErrLostOnly = errors.New("Lost and Found holds only what the daemon put there")

func MayCreateIn(parent stored.Item) error {
	if parent.Lost {
		return ErrLostOnly
	}
	return nil
}

func MayMove(src, srcDir, dst stored.Item) error {
	intoLost := dst.Lost && !src.Lost
	lostItself := src.Lost && !srcDir.Lost
	if intoLost || lostItself {
		return ErrLostOnly
	}
	return nil
}

func lostFolder(tx database.Tx, dirs []string, now time.Time) (string, []stored.Item, error) {
	parent := drivekinds.TopID
	var made []stored.Item
	for _, dir := range append([]string{drivekinds.LostName}, dirs...) {
		var have string
		err := tx.QueryRow(`SELECT id FROM items
			WHERE parent = ? AND name = ? AND lost = 1 AND kind = CAST(? AS INTEGER) AND trashed = 0`,
			parent, dir, drivekinds.KindDir).Scan(&have)
		if errors.Is(err, sql.ErrNoRows) {
			if have, err = drivekinds.NewLocalKey(); err != nil {
				return "", nil, err
			}
			d := stored.Item{Name: dir, Mime: driveapi.MimeFolder}
			_, err = tx.Exec(`INSERT INTO items(id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, `+
				`ctime, r_exists, lost)
				VALUES (?, ?, ?, ?, ?, ?, 0, 0, '', 0, ?, ?, 0, 1)`,
				have, drivekinds.KindDir, d.Mime, d.Name, parent, d.GroupName(), stamps.Nanos(now), stamps.Nanos(now))
			if err != nil {
				return "", nil, err
			}
			it, err := tx.Item(have)
			if err != nil {
				return "", nil, err
			}
			made = append(made, it)
		} else if err != nil {
			return "", nil, err
		}
		parent = have
	}
	return parent, made, nil
}

func AddLost(
	q *actionqueue.Queue, v database.Visible, id string, dirs []string, name, mime string, size int64,
	mtime time.Time, note *Note,
	now time.Time,
) error {
	t, err := q.Acquire(context.Background(), true, actionqueue.Name, actionqueue.Subtree(drivekinds.TopID))
	if err != nil {
		return err
	}
	defer t.Done()
	return filetree.Change(v, "add to Lost and Found", func(o filetree.Ops) error {
		tx := o.Tx()
		parent, _, err := lostFolder(tx, dirs, now)
		if err != nil {
			return err
		}
		it := stored.Item{Name: name, Mime: mime}
		_, err = tx.Exec(`INSERT INTO items(id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, ctime,`+
			` r_exists, dirty, lost)
			VALUES (?, ?, ?, ?, ?, ?, 0, ?, '', 0, ?, ?, 0, 1, 1)`,
			id, drivekinds.KindFile, it.Mime, it.Name, parent, it.GroupName(), size, stamps.Nanos(mtime), stamps.Nanos(now))
		if err != nil || note == nil {
			return err
		}

		lost, err := tx.Item(id)
		if err != nil {
			return err
		}
		_, err = addNote(tx, lost, *note, now)
		return err
	})
}

func LeaveLost(o filetree.Ops, had stored.Item, parent string) error {
	if !had.Lost {
		return nil
	}
	tx := o.Tx()
	var within bool
	err := tx.QueryRow(`SELECT lost FROM items WHERE id = ?`, parent).Scan(&within)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if within {
		return nil
	}
	inos, err := tx.Subtree(had.ID)
	if err != nil {
		return err
	}

	if err := ForgetNotes(o, inos...); err != nil {
		return err
	}
	if err := tx.Unshelve(inos...); err != nil {
		return err
	}
	return Prune(o, had.Parent)
}

func Prune(o filetree.Ops, id string) error {
	for {
		next, more, err := pruneStep(o, id)
		if err != nil || !more {
			return err
		}
		id = next
	}
}

func pruneStep(o filetree.Ops, id string) (parent string, more bool, err error) {
	tx := o.Tx()
	dir, shownAs, ok, err := prunable(tx, id)
	if !ok {
		return "", false, err
	}
	above, named, err := folderAbove(tx, dir.Parent)
	if err != nil {
		return "", false, err
	}
	res, err := tx.Exec(`DELETE FROM items WHERE ino = ? AND `+sqlEmptyUnsent, dir.Ino)
	if err != nil {
		return "", false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", false, nil
	}

	if named && shownAs != "" {
		o.Went(stored.Gone{Parent: above, Name: shownAs})
	}
	if named && dir.Name == drivekinds.LostName {
		if err := nameAnew(o, dir, above); err != nil {
			return "", false, err
		}
	}
	return dir.Parent, true, nil
}

func folderAbove(tx database.DB, id string) (above stored.Ino, named bool, err error) {
	err = tx.QueryRow(`SELECT ino FROM items WHERE id = ?`, id).Scan(&above)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	return above, err == nil, nil
}

func prunable(tx database.Tx, id string) (stored.Item, string, bool, error) {
	dir, err := tx.Item(id)
	if errors.Is(err, sql.ErrNoRows) {
		return dir, "", false, nil
	}
	if err != nil {
		return dir, "", false, err
	}
	var shownAs string
	if err := tx.QueryRow(`SELECT shown_as FROM items WHERE ino = ?`, dir.Ino).Scan(&shownAs); err != nil {
		return dir, "", false, err
	}
	return dir, shownAs, dir.Lost && dir.Kind == drivekinds.KindDir, nil
}

func nameAnew(o filetree.Ops, dir stored.Item, above stored.Ino) error {
	tx := o.Tx()
	rows, err := tx.Query(`SELECT shown_as FROM items WHERE parent = ? AND dname = ? AND shown_as != ''`, dir.Parent,
		drivekinds.LostName)
	if err != nil {
		return err
	}
	for rows.Next() {
		var was string
		if err := rows.Scan(&was); err != nil {
			rows.Close()
			return err
		}
		o.Went(stored.Gone{Parent: above, Name: was})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE items SET shown_as = '' WHERE parent = ? AND dname = ?`, dir.Parent, drivekinds.LostName)
	return err
}
