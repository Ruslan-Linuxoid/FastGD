package statekeys

import (
	"database/sql"
	"fmt"
	"strings"
)

type Reader interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func Value(q Reader, key Key) (string, error) {
	var v string
	err := q.QueryRow(`SELECT value FROM state WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

func ReadRoot(q Reader) (string, error) {
	id, err := Value(q, RootID)
	if err != nil {
		return "", fmt.Errorf("the root of My Drive: %w", err)
	}
	return id, nil
}

func Under(q Reader, prefix Prefix) (map[string]string, error) {
	rows, err := q.Query(`SELECT key, value FROM state WHERE key LIKE ? ESCAPE '\'`, likePrefix(prefix.String()))
	if err != nil {
		return nil, fmt.Errorf("state %s: %w", prefix, err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("state %s: %w", prefix, err)
		}
		out[strings.TrimPrefix(key, prefix.String())] = value
	}
	return out, rows.Err()
}

func likePrefix(p string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(p) + "%"
}

func ReadWith(q Reader, fields string) (bool, error) {
	have, err := Value(q, Fields)
	if err != nil {
		return false, fmt.Errorf("the fields of the tree: %w", err)
	}
	return have == fields, nil
}
