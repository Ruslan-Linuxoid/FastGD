package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

const connWait = time.Minute

var errConnWait = errors.New("no connection of the database came free in time")

type conn struct{ *sql.DB }

type stmts struct{ *sql.Tx }

type txn struct{ stmts }

type Tx = txn

type prepared struct{ *sql.Stmt }

func (c conn) Exec(query string, args ...any) (sql.Result, error) {
	return c.ExecContext(context.Background(), query, args...)
}

func (c conn) Query(query string, args ...any) (*sql.Rows, error) {
	return c.QueryContext(context.Background(), query, args...)
}

func (c conn) QueryRow(query string, args ...any) *sql.Row {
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
	return txn{stmts{tx}}, err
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
