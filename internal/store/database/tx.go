package database

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func syncOps(tx txn, ino stored.Ino) error {
	it, _, err := scanItem(tx.QueryRow(`SELECT `+itemCols+` FROM items WHERE ino = ?`, ino))
	if errors.Is(err, sql.ErrNoRows) {
		return dropOps(tx, ino)
	}
	if err != nil {
		return err
	}
	if it.MetaAsDrive() {
		if _, err := tx.Exec(`UPDATE items SET meta_dirty = 0 WHERE ino = ?1 AND ino NOT IN
			(SELECT ino FROM ops WHERE state = ?2)`, ino, stored.OpSending); err != nil {
			return err
		}
		it.MetaDirty = false
	}
	if !it.Pending() {
		return tx.DeleteOps(`ino = ?1 AND state != ?2`, ino, stored.OpSending)
	}
	id, err := queueOp(tx, ino)
	if err != nil {
		return err
	}
	return needCreation(tx, id, it.Parent)
}

func queueOp(tx txn, ino stored.Ino) (int64, error) {
	var id, earlier int64
	err := tx.QueryRow(`SELECT id FROM ops WHERE ino = ? AND state != ?`, ino, stored.OpSending).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):

		if err := tx.QueryRow(`SELECT coalesce(max(id), 0) FROM ops WHERE ino = ?`, ino).Scan(&earlier); err != nil {
			return 0, err
		}
		res, err := tx.Exec(`INSERT INTO ops(ino, state) VALUES (?, ?)`, ino, stored.OpQueued)
		if err != nil {
			return 0, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	case err != nil:
		return 0, err
	default:

		if _, err := tx.Exec(`DELETE FROM op_deps WHERE op = ?1 AND needs IN (
				SELECT o.id FROM ops o JOIN items f ON f.ino = o.ino
				WHERE f.r_exists = 0 AND f.kind = CAST(?2 AS INTEGER) AND o.ino != ?3)`,
			id, drivekinds.KindDir, ino); err != nil {
			return 0, err
		}
	}
	if earlier != 0 {
		if err := need(tx, id, earlier); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func needCreation(tx txn, id int64, parent string) error {
	var creation int64

	err := tx.QueryRow(`SELECT coalesce(min(o.id), 0) FROM ops o JOIN items p ON p.ino = o.ino WHERE p.id = ? AND `+
		`p.r_exists = 0`,
		parent).Scan(&creation)
	if err != nil || creation == 0 {
		return err
	}
	return need(tx, id, creation)
}

func need(tx txn, op, needs int64) error {
	var loop bool
	err := tx.QueryRow(`WITH RECURSIVE up(id) AS (
			SELECT ?
			UNION SELECT d.needs FROM op_deps d JOIN up ON d.op = up.id
		) SELECT EXISTS (SELECT 1 FROM up WHERE id = ?)`, needs, op).Scan(&loop)
	if err != nil || loop {
		return err
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO op_deps(op, needs) VALUES (?, ?)`, op, needs)
	return err
}

func dropOps(tx txn, ino stored.Ino) error { return tx.DeleteOps(`ino = ?1`, ino) }

func (s *Store) InTx(what string, change func(tx Tx) error) error {
	return inTx(s, what, func(tx txn) error { return change(tx) })
}

func (s *Store) Read() DB { return s.r }

func inTx(s *Store, what string, change func(tx txn) error) error {
	tx, err := s.w.Begin()
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if err := commit(tx); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func commit(tx txn) error {
	if err := nameShown(tx); err != nil {
		return err
	}
	return commitStep(tx)
}

func commitStep(tx txn) error {
	replacing, err := takeReplaced(tx)
	if err != nil {
		return err
	}
	if err := syncTouched(tx); err != nil {
		return err
	}
	for _, r := range replacing {
		if err := waitForReplacement(tx, r.target, r.by, r.waiters); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func syncTouched(tx txn) error {

	const passes = 4
	for pass := 0; ; pass++ {
		inos, err := inosOf(tx.Query(`SELECT t.ino FROM touched t LEFT JOIN items i ON i.ino = t.ino
			ORDER BY coalesce(i.kind != CAST(? AS INTEGER), 1), t.ino`, drivekinds.KindDir))
		if err != nil {
			return err
		}
		if len(inos) == 0 {
			return nil
		}
		if pass == passes {
			return fmt.Errorf("the operations of %d items do not settle in %d passes", len(inos), passes)
		}
		if _, err := tx.Exec(`DELETE FROM touched`); err != nil {
			return err
		}
		for _, ino := range inos {
			if err := syncOps(tx, ino); err != nil {
				return err
			}
		}
	}
}
