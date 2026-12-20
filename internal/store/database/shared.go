package database

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Snapshot interface {
	DB
	Rollback() error

	ShownWhere() string

	Item(id string) (stored.Item, error)

	Path(id string) (string, error)

	Visible(id string) error

	ShownItems(items []stored.Item) ([]stored.Item, error)

	Entries(items []stored.Item) ([]stored.Entry, error)

	Named(it stored.Item, name string) stored.Item

	Child(ino stored.Ino, name string) (dir, it stored.Item, err error)
}

func ReadSnapshot(s *Store, what string) (Snapshot, error) {
	tx, err := s.r.Begin()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return snapshot{tx.stmts, pathsOver(tx), s}, nil
}

type snapshot struct {
	stmts

	p *paths

	s *Store
}

func (snapshot) ShownWhere() string { return shown }

func (r snapshot) Item(id string) (stored.Item, error) {
	it, err := r.p.item(id)
	if err != nil {
		return stored.Item{}, err
	}
	return *it, nil
}

func (r snapshot) Path(id string) (string, error) { return r.p.of(id) }

func (r snapshot) Visible(id string) error { return r.p.visible(id) }

func (r snapshot) ShownItems(items []stored.Item) ([]stored.Item, error) {
	return r.p.shownItems(items)
}

func (r snapshot) Entries(items []stored.Item) ([]stored.Entry, error) { return r.p.entries(items) }

func (snapshot) Named(it stored.Item, name string) stored.Item {
	it.ShownAs = name
	return it
}
