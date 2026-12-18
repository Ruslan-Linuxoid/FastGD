package database

import (
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var driveCols = columnNames(true)

func swap(tx db, it, target stored.Item, parent, name string) error {

	if err := markReplaced(tx, target.Ino, it.Ino, true); err != nil {
		return err
	}
	placed := stored.Item{Name: name, Mime: target.Mime}
	type stmt struct {
		q    string
		args []any
	}
	stmts := []stmt{
		{`DELETE FROM pieces WHERE ino = ?`, []any{target.Ino}},
		{`DELETE FROM upload_sessions WHERE ino IN (?, ?)`, []any{target.Ino, it.Ino}},

		{`UPDATE items SET id = 'swap:' || id WHERE ino = ?`, []any{target.Ino}},
		{`UPDATE items SET (id, ` + driveCols + `) = (SELECT ?, ` + driveCols + ` FROM items WHERE ino = ?),
			name = ?, parent = ?, dname = ?, trashed = 0, dirty = 1, meta_dirty = 1, base = 0, base_tail = 0,
			lost = 0, service = 0, reseal_only = 0 WHERE ino = ?`,
			[]any{target.ID, target.Ino, name, parent, placed.GroupName(), it.Ino}},
	}
	if !it.NeverTried() {
		if !it.RExists {

			it.RName, it.RParent, it.RMtime = it.Name, it.Parent, it.Mtime
		}
		had := stored.Item{Name: it.RName, Mime: it.Mime}

		held := driveValues(it)
		stmts = append(stmts, stmt{`UPDATE items SET (id, ` + driveCols + `) = (?` + strings.Repeat(", ?", len(held)) + `),
			name = ?, parent = ?, dname = ?, mtime = ?, trashed = 1, meta_dirty = 1, dirty = 0, base = 0, base_tail = 0 ` +
			`WHERE ino = ?`,
			append(append([]any{it.ID}, held...), it.RName, it.RParent, had.GroupName(), stamps.Nanos(it.RMtime), target.Ino)})
	} else {
		stmts = append(stmts, stmt{`DELETE FROM items WHERE ino = ?`, []any{target.Ino}})
	}
	for _, st := range stmts {
		if _, err := tx.Exec(st.q, st.args...); err != nil {
			return err
		}
	}

	return putState(tx, statekeys.Swapped.Of(target.ID), it.ID)
}

type replacing struct {
	target, by stored.Ino
	waiters    []int64
}

func markReplaced(tx db, target, by stored.Ino, fresh bool) error {
	if _, err := tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS replaced(target INTEGER PRIMARY KEY, by INTEGER NOT NULL,
		fresh INTEGER NOT NULL)`); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT OR REPLACE INTO replaced(target, by, fresh) VALUES (?, ?, ?)`, target, by, fresh)
	return err
}

func takeReplaced(tx txn) ([]replacing, error) {
	out, fresh, err := readReplaced(tx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].waiters, err = waitingFor(tx, out[i].target); err != nil {
			return nil, err
		}
		if fresh[i] {
			if err := dropOps(tx, out[i].target); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func readReplaced(tx txn) ([]replacing, []bool, error) {
	var noted int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_temp_master WHERE name = 'replaced'`).Scan(&noted); err != nil ||
		noted == 0 {
		return nil, nil, err
	}
	rows, err := tx.Query(`DELETE FROM replaced RETURNING target, by, fresh`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []replacing
	var fresh []bool
	for rows.Next() {
		var r replacing
		var f bool
		if err := rows.Scan(&r.target, &r.by, &f); err != nil {
			return nil, nil, err
		}
		out, fresh = append(out, r), append(fresh, f)
	}
	return out, fresh, rows.Err()
}

func waitForReplacement(tx txn, target, by stored.Ino, waiters []int64) error {
	var trashing, arriving int64
	if err := tx.QueryRow(`SELECT coalesce(max(id), 0) FROM ops WHERE ino = ? AND state != ?`, target,
		stored.OpSending).Scan(&trashing); err != nil {
		return err
	}
	if err := tx.QueryRow(arrivingOp, by).Scan(&arriving); err != nil {
		return err
	}
	if arriving == 0 {
		return nil
	}
	if trashing != 0 {
		waiters = append(waiters, trashing)
	}
	for _, w := range waiters {
		if err := need(tx, w, arriving); err != nil {
			return err
		}
	}
	return nil
}

func waitingFor(tx txn, ino stored.Ino) ([]int64, error) {
	rows, err := tx.Query(`SELECT DISTINCT d.op FROM op_deps d JOIN ops n ON n.id = d.needs JOIN ops o ON o.id = d.op
		WHERE n.ino = ?1 AND o.ino != ?1`, ino)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *local) Unswapped() (map[string]string, error) {
	return statekeys.Under((*Store)(s).r, statekeys.Swapped)
}

func (s *local) Swapped(id string) error { return (*Store)(s).DeleteState(statekeys.Swapped.Of(id)) }
