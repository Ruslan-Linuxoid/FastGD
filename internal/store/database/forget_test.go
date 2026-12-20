//go:build testhooks

package database

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/readcache"
)

func TestAWritePastTheStoreDropsTheListing(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	listed(t, s)
	db, err := sql.Open("sqlite", "file:"+s.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(context.Background(), `DELETE FROM items WHERE id = 'a'`); err != nil {
		t.Fatal(err)
	}
	readcache.Forget(s.path)
	if _, err := s.Lookup("d", "a.txt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a.txt after its row is gone: %v, want ErrNotFound", err)
	}
}
