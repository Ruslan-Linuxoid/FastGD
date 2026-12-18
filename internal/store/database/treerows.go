package database

import (
	"database/sql"
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (tx txn) Item(id string) (stored.Item, error) { return itemByID(tx, id) }

func (tx txn) ByIno(ino stored.Ino) (stored.Item, error) {
	it, _, err := scanItem(tx.QueryRow(`SELECT `+itemCols+` FROM items WHERE ino = ?`, ino))
	if errors.Is(err, sql.ErrNoRows) {
		return stored.Item{}, ErrNotFound
	}
	return it, err
}

func (tx txn) Subtree(id string) ([]stored.Ino, error) { return subtree(tx, id) }

func (tx txn) SetService(id string, on bool) error { return setService(tx, id, on) }

func (tx txn) MarkReplaced(target, by stored.Ino) error { return markReplaced(tx, target, by, false) }

func (tx txn) Swap(it, target stored.Item, parent, name string) error {
	return swap(tx, it, target, parent, name)
}

func (tx txn) Upsert(it stored.Item) error {
	_, err := tx.Exec(upsertItem, upsertArgs(it)...)
	return err
}
