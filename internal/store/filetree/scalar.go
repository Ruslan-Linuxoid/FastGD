package filetree

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func Scalar[T any](q database.DB, op, query string, args ...any) (T, error) {
	var v T
	if err := q.QueryRow(query, args...).Scan(&v); err != nil {
		return v, fmt.Errorf("%s: %w", op, err)
	}
	return v, nil
}
