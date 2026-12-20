package database

import (
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func listed(t *testing.T, s *Store) stored.Item {
	t.Helper()
	setRoot(t, s)
	mustPut(t, s, dir("d", "root", "d"), file("a", "d", "a.txt"))
	if kids, err := s.Children("d"); err != nil || len(kids) != 1 {
		t.Fatalf("d lists %+v, %v", kids, err)
	}
	a, err := s.Lookup("d", "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAListingAnswersItsItemsWithoutTheDatabase(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	a := listed(t, s)
	if err := s.r.Close(); err != nil {
		t.Fatal(err)
	}
	if it, err := s.Lookup("d", "a.txt"); err != nil || it.ID != "a" {
		t.Errorf("a.txt by name after the listing: %+v, %v", it, err)
	}
	if it, err := s.ByIno(a.Ino); err != nil || it.ID != "a" {
		t.Errorf("a.txt by inode after the listing: %+v, %v", it, err)
	}
	if _, err := s.Lookup("d", "b.txt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a name the listing has not: %v, want ErrNotFound", err)
	}
}

func TestALookupAfterAListingSeesAWriteSinceIt(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	a := listed(t, s)
	mustPut(t, s, file("a", "d", "b.txt"))
	if _, err := s.Lookup("d", "a.txt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old name after a rename: %v, want ErrNotFound", err)
	}
	if it, err := s.Lookup("d", "b.txt"); err != nil || it.ID != "a" {
		t.Errorf("the new name after a rename: %+v, %v", it, err)
	}
	if it, err := s.ByIno(a.Ino); err != nil || it.Name != "b.txt" {
		t.Errorf("the item by inode after a rename: %+v, %v", it, err)
	}
	if kids, err := s.Children("d"); err != nil || len(kids) != 1 || kids[0].Display != "b.txt" {
		t.Errorf("the listing after a rename: %+v, %v, want b.txt", kids, err)
	}
}

func TestAListingAnswersTheNextListingWithoutTheDatabase(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	listed(t, s)
	if err := s.r.Close(); err != nil {
		t.Fatal(err)
	}
	if kids, err := s.Children("d"); err != nil || len(kids) != 1 || kids[0].Display != "a.txt" {
		t.Errorf("the next listing of d: %+v, %v, want a.txt", kids, err)
	}
}

func TestAWriteBesideItemsKeepsTheListing(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	listed(t, s)
	if err := s.SetState(statekeys.LastPoll, "1"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteState(statekeys.LastPoll); err != nil {
		t.Fatal(err)
	}
	err := s.InTx("add usage", func(tx Tx) error {
		tx.Beside()
		_, err := tx.Exec(`INSERT INTO usage(minute, units, bytes) VALUES (1, 100, 0)`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.r.Close(); err != nil {
		t.Fatal(err)
	}
	if it, err := s.Lookup("d", "a.txt"); err != nil || it.ID != "a" {
		t.Errorf("a.txt by name after writes beside items: %+v, %v", it, err)
	}
}

func TestNoTriggerStandsOnTheTablesWrittenBesideItems(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	var n int
	err := s.r.QueryRow(`SELECT count(*) FROM sqlite_master
		WHERE type = 'trigger' AND tbl_name IN ('state', 'usage')`).Scan(&n)
	if err != nil || n != 0 {
		t.Errorf("triggers on the state and the usage: %d, %v", n, err)
	}
}

func TestAListingAWriteLandedInIsNotKept(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, dir("d", "root", "d"), file("a", "d", "a.txt"))
	betweenReads(s, func() {
		betweenReads(s, nil)
		mustPut(t, s, file("a", "d", "b.txt"))
	})
	if kids, err := s.Children("d"); err != nil || len(kids) != 1 || kids[0].Display != "a.txt" {
		t.Fatalf("the listing a rename landed in: %+v, %v, want a.txt", kids, err)
	}
	if it, err := s.Lookup("d", "b.txt"); err != nil || it.ID != "a" {
		t.Errorf("the new name after the listing: %+v, %v", it, err)
	}
}
