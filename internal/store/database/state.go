package database

import (
	"database/sql"
	"errors"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"

	_ "modernc.org/sqlite"
)

type DB interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type db = DB

func exec(q db, op, query string, args ...any) error {
	if _, err := q.Exec(query, args...); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}

func scalar[T any](q db, op, query string, args ...any) (T, error) {
	var v T
	if err := q.QueryRow(query, args...).Scan(&v); err != nil {
		return v, fmt.Errorf("%s: %w", op, err)
	}
	return v, nil
}

func putState(q db, key statekeys.Key, value string) error {
	_, err := q.Exec(`INSERT INTO state(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value)
	return err
}

func (s *local) KeepRevision(id, rev string) error {
	return (*Store)(s).SetState(statekeys.KeptRevision.Of(id), rev)
}

func (s *local) KeptRevision(id string) (string, error) {
	rev, _, err := (*Store)(s).GetState(statekeys.KeptRevision.Of(id))
	return rev, err
}

func (s *local) KeptRevisions() (map[string]string, error) {
	return statekeys.Under((*Store)(s).r, statekeys.KeptRevision)
}

func (s *local) ForgetKeptRevision(id string) error {
	return (*Store)(s).DeleteState(statekeys.KeptRevision.Of(id))
}

func (s *Store) GetState(key statekeys.Key) (string, bool, error) {
	var v string
	err := s.r.QueryRow(`SELECT value FROM state WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("state %s: %w", key, err)
	}
	return v, true, nil
}

func (s *Store) SetState(key statekeys.Key, value string) error {
	if err := putState(conn{DB: s.w.DB}, key, value); err != nil {
		return fmt.Errorf("set state %s: %w", key, err)
	}
	return nil
}

func (s *Store) DeleteState(key statekeys.Key) error {
	return exec(conn{DB: s.w.DB}, "delete state "+key.String(), `DELETE FROM state WHERE key = ?`, key)
}

func (tx txn) SetState(key statekeys.Key, value string) error {
	if err := putState(tx, key, value); err != nil {
		return fmt.Errorf("set state %s: %w", key, err)
	}
	return nil
}

func (tx txn) DeleteState(key statekeys.Key) error {
	return exec(tx, "delete state "+key.String(), `DELETE FROM state WHERE key = ?`, key)
}
