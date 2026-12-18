package upload

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
)

type Rows struct{ s *database.Store }

func NewRows(s *database.Store) Rows { return Rows{s} }

type Op struct {
	ID    int64
	Ino   stored.Ino
	State stored.OpState

	Attempts  int
	NextTry   time.Time
	LastError string

	Refused    int
	refusedFor string

	Busy    int
	busyFor string
}

const opCols = `id, ino, state, attempts, next_try, last_error, refused, refused_for, busy, busy_for`

func scanOps(rows *sql.Rows) ([]Op, error) {
	defer rows.Close()
	var out []Op
	for rows.Next() {
		var op Op
		var next int64
		err := rows.Scan(&op.ID, &op.Ino, &op.State, &op.Attempts, &next, &op.LastError, &op.Refused, &op.refusedFor,
			&op.Busy, &op.busyFor)
		if err != nil {
			return nil, err
		}
		op.NextTry = stamps.FromNanos(next)
		out = append(out, op)
	}
	return out, rows.Err()
}

func touch(tx database.DB, ino stored.Ino) error {
	_, err := tx.Exec(`INSERT OR IGNORE INTO touched(ino) VALUES (?)`, ino)
	return err
}

func single(tx database.Tx, ino stored.Ino, keep int64) error {
	if err := tx.DeleteOps(`ino = ?1 AND id != ?2`, ino, keep); err != nil {
		return err
	}
	return touch(tx, ino)
}

func prefixed(prefix, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = prefix + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

func (r Rows) SeedOps() error {
	return r.s.InTx("seed operations", func(tx database.Tx) error {
		_, err := tx.Exec(`INSERT OR IGNORE INTO touched(ino) SELECT ino FROM items
			WHERE (dirty = 1 OR r_exists = 0 OR meta_dirty = 1) AND ino NOT IN (SELECT ino FROM ops)`)
		return err
	})
}

func (r Rows) RequeueSending(sending ...stored.Ino) error {
	rows, err := r.s.Read().Query(`SELECT `+opCols+` FROM ops WHERE state = ?`, stored.OpSending)
	if err != nil {
		return fmt.Errorf("requeue operations: %w", err)
	}
	ops, err := scanOps(rows)
	if err != nil {
		return fmt.Errorf("requeue operations: %w", err)
	}
	for _, op := range ops {
		if slices.Contains(sending, op.Ino) {
			continue
		}
		if err := r.requeueOp(op); err != nil {
			return err
		}
	}
	return nil
}

func (r Rows) Ops(ino stored.Ino) ([]Op, error) {
	rows, err := r.s.Read().Query(`SELECT `+opCols+` FROM ops WHERE ino = ? ORDER BY id`, ino)
	if err != nil {
		return nil, fmt.Errorf("operations: %w", err)
	}
	out, err := scanOps(rows)
	if err != nil {
		return nil, fmt.Errorf("operations: %w", err)
	}
	return out, nil
}

func (r Rows) CountOps() (int, error) {
	var n int
	if err := r.s.Read().QueryRow(`SELECT count(*) FROM ops`).Scan(&n); err != nil {
		return 0, fmt.Errorf("operations: %w", err)
	}
	return n, nil
}

func (r Rows) HasOps() (bool, error) {
	var left bool
	if err := r.s.Read().QueryRow(`SELECT EXISTS (SELECT 1 FROM ops)`).Scan(&left); err != nil {
		return false, fmt.Errorf("operations: %w", err)
	}
	return left, nil
}

func (r Rows) write(what, query string, args ...any) error {
	return r.s.InTx(what, func(tx database.Tx) error {
		_, err := tx.Exec(query, args...)
		return err
	})
}

func (r Rows) settle(ino stored.Ino) error {
	return r.s.InTx("settle an item before its request", func(tx database.Tx) error {
		return tx.SettleMeta(ino)
	})
}

func (r Rows) startOp(id int64) error {
	return r.write("start an operation", `UPDATE ops SET state = ? WHERE id = ?`, stored.OpSending, id)
}

func (r Rows) doneOp(op Op) error {
	return r.s.InTx("finish an operation", func(tx database.Tx) error {
		if err := tx.DeleteOps(`id = ?1`, op.ID); err != nil {
			return err
		}

		return touch(tx, op.Ino)
	})
}

func (r Rows) readyOps(now time.Time, limit int, skip []stored.Ino) ([]Op, error) {
	q := `SELECT ` + prefixed("o.",
		opCols) + ` FROM ops o JOIN items c ON c.ino = o.ino LEFT JOIN items p ON p.id = c.parent
		WHERE o.state != ? AND o.next_try <= ? AND c.upload_after <= ?
			AND NOT EXISTS (SELECT 1 FROM op_deps d JOIN ops n ON n.id = d.needs WHERE d.op = o.id)
			AND (p.r_exists = 1 OR c.trashed = 1)`
	args := []any{stored.OpSending, stamps.Nanos(now), stamps.Nanos(now)}
	waiting, err := saveover.Waiting(r.s.Read())
	if err != nil {
		return nil, fmt.Errorf("ready operations: %w", err)
	}
	skip = append(slices.Clip(skip), waiting...)
	if len(skip) > 0 {
		q += ` AND o.ino NOT IN (?` + strings.Repeat(", ?", len(skip)-1) + `)`
		for _, ino := range skip {
			args = append(args, ino)
		}
	}
	rows, err := r.s.Read().Query(q+` ORDER BY o.next_try, o.id LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("ready operations: %w", err)
	}
	out, err := scanOps(rows)
	if err != nil {
		return nil, fmt.Errorf("ready operations: %w", err)
	}
	return out, nil
}

func (r Rows) successors(id int64) ([]stored.Ino, error) {
	rows, err := r.s.Read().Query(`WITH RECURSIVE down(id) AS (
			SELECT op FROM op_deps WHERE needs = ?
			UNION SELECT d.op FROM op_deps d JOIN down ON d.needs = down.id
		) SELECT `+opCols+` FROM ops WHERE id IN (SELECT id FROM down) ORDER BY id`, id)
	if err != nil {
		return nil, fmt.Errorf("successors: %w", err)
	}
	ops, err := scanOps(rows)
	if err != nil {
		return nil, fmt.Errorf("successors: %w", err)
	}
	out := make([]stored.Ino, len(ops))
	for i, op := range ops {
		out[i] = op.Ino
	}
	return out, nil
}
