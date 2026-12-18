package database

import (
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAChangeAndItsShownNameAreOneTransaction(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	if _, err := s.w.Exec(`CREATE TRIGGER refuse_names BEFORE UPDATE OF shown_as ON items
		WHEN NEW.shown_as != '' BEGIN SELECT RAISE(ABORT, 'the disk is full'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.PutItems([]stored.Item{file("a", "root", "a.txt")}); err == nil {
		t.Fatal("scenario not built: the shown name was written")
	}
	if it, err := s.ByID("a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after a failed write of its name the item is there as %+v, %v", it, err)
	}
	if _, err := s.w.Exec(`DROP TRIGGER refuse_names`); err != nil {
		t.Fatal(err)
	}
	mustPut(t, s, file("a", "root", "a.txt"))
	wantShown(t, s, "root", map[string]string{"a.txt": "a"})
}
