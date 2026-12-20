package database

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/readcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/schema"
)

var ErrNewerSchema = errors.New("the database is of a newer build")

func dsn(path string, readOnly bool) string {
	q := url.Values{"_pragma": {"busy_timeout(10000)", "journal_mode(WAL)", "synchronous(FULL)"}}
	if readOnly {
		q["_pragma"] = append(q["_pragma"], "query_only(1)")
	}
	return uri(path, q)
}

func uri(path string, q url.Values) string {
	u := url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}
	return u.String()
}

const readConns = 8

func Open(path string) (*Store, error) {
	s, _, err := OpenForUpgrade(path)
	if err != nil {
		return nil, err
	}
	if err := UpgradeOf(s).Ready(); err != nil {
		s.w.Close()
		return nil, err
	}
	return s, nil
}

func OpenForUpgrade(path string) (s *Store, version int, err error) {
	w, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		return nil, 0, err
	}
	w.SetMaxOpenConns(1)
	c := conn{DB: w, writes: &readcache.Writes{}}

	if _, err := c.Exec(`CREATE TABLE IF NOT EXISTS touched (ino INTEGER PRIMARY KEY) WITHOUT ROWID`); err != nil {
		w.Close()
		return nil, 0, fmt.Errorf("open %s: %w", path, err)
	}
	if err := c.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		w.Close()
		return nil, 0, fmt.Errorf("open %s: %w", path, err)
	}
	s = &Store{w: c, path: path, Listed: readcache.Listing{Writes: c.writes}}
	s.Listed.Opened(path)
	return s, version, nil
}

func (s *upgrade) Ready() error {
	var v int
	if err := s.w.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return fmt.Errorf("open %s: %w", s.path, err)
	}
	if err := checkSchema(s.path, v); err != nil {
		return err
	}
	if err := createSchema((*Store)(s)); err != nil {
		return err
	}
	r, err := sql.Open("sqlite", dsn(s.path, true))
	if err != nil {
		return err
	}
	r.SetMaxOpenConns(readConns)
	s.r = conn{DB: r, prep: &readcache.Statements{}}
	return nil
}

func (s *upgrade) Step(change func(tx DB) error) error {
	tx, err := s.w.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	return commitStep(tx)
}

func checkSchema(path string, v int) error {
	if v > schema.Version {
		return fmt.Errorf("%w: %s has schema %d, this build knows none after %d", ErrNewerSchema, path, v, schema.Version)
	}
	if v != 0 && v != schema.Version {
		return fmt.Errorf("%s has schema %d, this build needs %d: delete it to reload from Drive; the content of "+
			"files that did not reach Drive then stays in content under their fileIds until the cache needs its room", path, v,
			schema.Version)
	}
	return nil
}

func createSchema(s *Store) error {
	if _, err := s.w.Exec(schema.SQL); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}
	if err := renameGroups(s); err != nil {
		return err
	}

	if err := nameAll(s); err != nil {
		return err
	}
	if _, err := s.w.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schema.Version)); err != nil {
		return err
	}
	return nil
}

func (s *Store) Close() error {
	var err error
	if s.r.DB != nil {
		if s.r.prep != nil {
			s.r.prep.Close()
		}
		err = s.r.Close()
	}
	if werr := s.w.Close(); err == nil {
		err = werr
	}
	return err
}
