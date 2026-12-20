//go:build testhooks

package fstest

import (
	"context"
	"database/sql"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/readcache"
)

func ExecSQL(path, q string) error {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	defer db.Close()
	for _, trigger := range []string{"items_changed", "items_made", "items_gone", "items_renamed"} {
		if _, err := db.ExecContext(context.Background(), `DROP TRIGGER IF EXISTS `+trigger); err != nil {
			return err
		}
	}
	_, err = db.ExecContext(context.Background(), q)
	readcache.Forget(path)
	return err
}

func ExecSQLScan(path, q string, dst ...any) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	return db.QueryRowContext(context.Background(), q).Scan(dst...)
}
