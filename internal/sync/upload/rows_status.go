package upload

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func FailingIn(q database.DB) ([]Op, error) {
	rows, err := q.Query(`SELECT ` + opCols + ` FROM ops o
		WHERE o.attempts > 0 AND o.id = (SELECT min(id) FROM ops WHERE ino = o.ino) ORDER BY o.next_try`)
	if err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}
	ops, err := scanOps(rows)
	if err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}
	return ops, nil
}

func WaitingIn(q database.DB) (int, error) {
	var n int
	if err := q.QueryRow(`SELECT count(*) FROM ops`).Scan(&n); err != nil {
		return 0, fmt.Errorf("status: %w", err)
	}
	return n, nil
}
