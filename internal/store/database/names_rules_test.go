package database

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func staleGroups(t *testing.T, s *Store) []string {
	t.Helper()
	rows, err := s.r.Query(`SELECT ` + itemCols + ` FROM items`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		it, dname, err := scanItem(rows)
		if err != nil {
			t.Fatal(err)
		}
		if dname != it.GroupName() {
			out = append(out, it.Name+" stored as "+dname)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNamesOfGroupsFollowTheRulesOfTheBuild(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	setRoot(t, s)
	mustPut(t, s, stored.Item{
		ID: "doc", Kind: drivekinds.KindDoc, Mime: drivekinds.GooglePrefix + "document", Name: "Report",
		Parent: "root",
	})
	spoil := func() {
		t.Helper()
		if _, err := s.w.Exec(`UPDATE items SET dname = 'of other rules' WHERE id = 'doc'`); err != nil {
			t.Fatal(err)
		}
	}
	reopen := func() {
		t.Helper()
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if s, err = Open(path); err != nil {
			t.Fatal(err)
		}
	}

	spoil()
	reopen()
	if stale := staleGroups(t, s); len(stale) != 1 {
		t.Fatalf("a database of this build's rules was gone over: %q", stale)
	}

	if err := s.SetState(statekeys.NameRules, "1"); err != nil {
		t.Fatal(err)
	}
	reopen()
	defer s.Close()
	if stale := staleGroups(t, s); len(stale) != 0 {
		t.Fatalf("after the opening of a database of older rules: %q", stale)
	}
	if rules, _, err := s.GetState(statekeys.NameRules); err != nil || rules != strconv.Itoa(nameRules) {
		t.Fatalf("the database tells the rules %q: %v", rules, err)
	}
}
