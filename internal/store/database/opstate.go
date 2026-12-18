package database

const arrivingOp = `SELECT coalesce(max(id), 0) FROM ops WHERE ino = ?1
	AND EXISTS (SELECT 1 FROM items WHERE ino = ?1 AND ` + sqlContentLocal + `)`

func (tx txn) DeleteOps(where string, args ...any) error {
	for _, q := range []string{
		`DELETE FROM op_deps WHERE EXISTS (SELECT 1 FROM ops WHERE id IN (op_deps.op, op_deps.needs) AND (` +
			where + `))`,
		`DELETE FROM ops WHERE ` + where,
	} {
		if _, err := tx.Exec(q, args...); err != nil {
			return err
		}
	}
	return nil
}

const (
	sqlContentLocal = `(dirty = 1 OR r_exists = 0)`
)
