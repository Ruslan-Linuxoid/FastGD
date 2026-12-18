package upload

import (
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (op Op) busyWith(it stored.Item) int {
	if op.busyFor != asked(it) {
		return 1
	}
	return op.Busy + 1
}

func (op Op) refusedWith(it stored.Item) int {
	if op.refusedFor != asked(it) {
		return 1
	}
	return op.Refused + 1
}

type failure int

const (
	failed failure = iota

	failedOffline

	failedRefused

	failedBusy
)

func asked(it stored.Item) string {
	return fmt.Sprintf("%s\x00%s\x00%t\x00%d\x00%d", it.Name, it.Parent, it.Trashed, stamps.Nanos(it.Mtime), it.Gen)
}

func (r Rows) RetryNetFailures() error {
	return r.s.InTx("retry network failures", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE ops SET next_try = 0, net = 0 WHERE net = 1`)
		return err
	})
}

func (r Rows) requeueOp(op Op) error {
	return r.s.InTx("requeue an operation", func(tx database.Tx) error {
		if err := single(tx, op.Ino, op.ID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE ops SET state = ?, next_try = CASE WHEN noted = 1 THEN 0 ELSE next_try END, noted = 0
			WHERE id = ? AND state = ?`, stored.OpQueued, op.ID, stored.OpSending)
		return err
	})
}

func (r Rows) forgetFutureWaits(now time.Time, longest time.Duration) error {
	end := now.Add(longest)
	limit := stamps.Nanos(end)

	var late bool
	err := r.s.Read().QueryRow(`SELECT EXISTS (SELECT 1 FROM ops o JOIN items c ON c.ino = o.ino
		WHERE o.state != ? AND o.next_try > ? OR c.upload_after > ?)`, stored.OpSending, limit, limit).Scan(&late)
	if err != nil || !late {
		if err != nil {
			err = fmt.Errorf("forget future waits: %w", err)
		}
		return err
	}
	if err := r.write("forget future waits", `UPDATE ops SET next_try = ? WHERE state != ? AND next_try > ?`,
		stamps.Nanos(now), stored.OpSending, limit); err != nil {
		return err
	}
	return r.s.InTx("forget future waits", func(tx database.Tx) error { return tx.UploadsDueAt(now, end) })
}

func (r Rows) hurry() error {
	return r.write("hurry", `UPDATE ops SET next_try = 0
		WHERE state != ? AND next_try != 0 AND busy = 0 AND refused = 0`, stored.OpSending)
}

func (r Rows) noteTry(op Op, attempts int, next time.Time, msg string) error {
	return r.write("note a failed try",
		`UPDATE ops SET attempts = ?, next_try = ?, last_error = ?, noted = 1 WHERE id = ? AND state = ?`,
		attempts, stamps.Nanos(next), msg, op.ID, stored.OpSending)
}

func (r Rows) takeBackTry(op Op) error {
	return r.write("note a failed try",
		`UPDATE ops SET attempts = attempts - noted, next_try = 0, last_error = '', noted = 0
		WHERE id = ? AND state = ? AND noted = 1`, op.ID, stored.OpSending)
}

func (r Rows) failOp(op Op, attempts int, next time.Time, msg string, why failure) error {
	net, refused, busy := why == failedOffline, why == failedRefused, why == failedBusy
	return r.s.InTx("fail an operation", func(tx database.Tx) error {
		if err := single(tx, op.Ino, op.ID); err != nil {
			return err
		}

		var it stored.Item
		items, err := database.ItemsWhere(tx, `ino = ?`, op.Ino)
		if err != nil {
			return err
		}
		if len(items) > 0 {
			it = items[0]
		}
		_, err = tx.Exec(`UPDATE ops SET state = ?9, attempts = ?1, next_try = ?2, last_error = ?3, noted = 0, net = ?7,
			refused = CASE WHEN NOT ?4 THEN 0 WHEN refused_for = ?5 THEN refused + 1 ELSE 1 END,
			refused_for = CASE WHEN ?4 THEN ?5 ELSE '' END,
			busy = CASE WHEN busy_for != ?5 THEN ?8 ELSE busy + ?8 END,
			busy_for = CASE WHEN ?8 OR busy_for = ?5 THEN ?5 ELSE '' END WHERE id = ?6`,
			attempts, stamps.Nanos(next), msg, refused, asked(it), op.ID, net, busy, stored.OpFailed)
		return err
	})
}
