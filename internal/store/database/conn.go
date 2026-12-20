package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/readcache"
)

const connWait = time.Minute

var errConnWait = errors.New("no connection of the database came free in time")

type conn struct {
	*sql.DB

	prep   *readcache.Statements
	writes *readcache.Writes
}

type stmts struct{ *sql.Tx }

type txn struct {
	stmts

	writes *readcache.Writes

	beside *bool
}

func (t txn) Commit() error {
	if *t.beside {
		return t.Tx.Commit()
	}
	return t.writes.Around(t.Tx.Commit)
}

func (t txn) Beside() { *t.beside = true }

type Tx = txn

type prepared struct{ *sql.Stmt }

func (c conn) Exec(query string, args ...any) (sql.Result, error) {
	var res sql.Result
	err := c.writes.Around(func() (err error) {
		res, err = c.ExecContext(context.Background(), query, args...)
		return err
	})
	return res, err
}

func (c conn) Query(query string, args ...any) (*sql.Rows, error) {
	if st := c.prep.Of(c.DB, query); st != nil {
		return st.QueryContext(context.Background(), args...)
	}
	return c.QueryContext(context.Background(), query, args...)
}

func (c conn) QueryRow(query string, args ...any) *sql.Row {
	if st := c.prep.Of(c.DB, query); st != nil {
		return st.QueryRowContext(context.Background(), args...)
	}
	return c.QueryRowContext(context.Background(), query, args...)
}

func (c conn) Begin() (txn, error) {
	ctx, cancel := context.WithCancel(context.Background())
	late := clock.Real{}.AfterFunc(connWait, cancel)
	tx, err := c.BeginTx(ctx, nil)
	if !late.Stop() {
		if err == nil {
			_ = tx.Rollback()
		}
		return txn{}, errConnWait
	}
	return txn{stmts{tx}, c.writes, new(bool)}, err
}

func (t stmts) Exec(query string, args ...any) (sql.Result, error) {
	return t.ExecContext(context.Background(), query, args...)
}

func (t stmts) Query(query string, args ...any) (*sql.Rows, error) {
	return t.QueryContext(context.Background(), query, args...)
}

func (t stmts) QueryRow(query string, args ...any) *sql.Row {
	return t.QueryRowContext(context.Background(), query, args...)
}

func (t stmts) Prepare(query string) (prepared, error) {
	st, err := t.PrepareContext(context.Background(), query)
	return prepared{st}, err
}

func (p prepared) Exec(args ...any) (sql.Result, error) {
	return p.ExecContext(context.Background(), args...)
}
