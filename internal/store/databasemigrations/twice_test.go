package databasemigrations

import (
	"database/sql"
	"fmt"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func stepped(t *testing.T, n int) string {
	t.Helper()
	path := fixture(t, "v0.0.2.db")
	s, _, err := database.OpenForUpgrade(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range steps() {
		for range n {
			if err := st.run(s); err != nil {
				t.Fatalf("the step to schema %d: %v", st.to, err)
			}
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func dump(t *testing.T, path string) []string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	out := make([]string, 0, 64)
	for _, q := range []string{`SELECT type, name, coalesce(sql, '') FROM sqlite_master ORDER BY type, name`,
		`SELECT * FROM items ORDER BY ino`, `SELECT * FROM state ORDER BY key`} {
		out = append(out, rows(t, db, q)...)
	}
	return out
}

func rows(t *testing.T, db *sql.DB, q string) []string {
	t.Helper()
	r, err := db.QueryContext(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cols, err := r.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for r.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := r.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprint(cols, vals))
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAStepRunTwiceLeavesTheSameDatabase(t *testing.T) {
	t.Parallel()
	once, twice := dump(t, stepped(t, 1)), dump(t, stepped(t, 2))
	if !slices.Equal(once, twice) {
		t.Fatalf("the steps run twice leave\n%q\nonce\n%q", twice, once)
	}
}
