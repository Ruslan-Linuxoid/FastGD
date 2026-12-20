package database

import (
	"database/sql"
	"fmt"
	"net/url"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/schema"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type ReadOnly struct {
	s *Store
}

func OpenReadOnly(path string) (*ReadOnly, error) {
	db, err := sql.Open("sqlite", uri(path, url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(10000)"}}))
	if err != nil {
		return nil, err
	}
	var v int
	if err := (conn{DB: db}).QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if v != schema.Version {
		db.Close()
		return nil, fmt.Errorf("%s has schema %d, this build reads %d", path, v, schema.Version)
	}
	return &ReadOnly{s: &Store{r: conn{DB: db}}}, nil
}

func (ro *ReadOnly) Close() error { return ro.s.r.Close() }

func (ro *ReadOnly) Snapshot(read func(q DB) error) error {
	tx, err := ro.s.r.Begin()
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	defer tx.Rollback()
	if err := read(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	return nil
}

func (ro *ReadOnly) CachedPieces() ([]stored.CachedPiece, error) {
	return ro.s.Content().CachedPieces()
}

func (ro *ReadOnly) Dirty() ([]stored.Item, error) { return ro.s.Content().Dirty() }

func (ro *ReadOnly) ByIno(ino stored.Ino) (stored.Item, error) { return ro.s.ByIno(ino) }

func (ro *ReadOnly) Path(id string) (string, error) { return ro.s.Path(id) }

func (ro *ReadOnly) LastPath(id string) (string, error) { return ro.s.LastPath(id) }
