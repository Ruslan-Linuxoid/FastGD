package database

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var errRead = errors.New("the disk does not answer")

type failingDB struct{ DB }

func (failingDB) Query(string, ...any) (*sql.Rows, error) { return nil, errRead }

func TestAReadThatFailsIsNoShortcutOutOfSight(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	link := shortcut("s1", "root", "to top", "top")
	mustPut(t, s, file("top", "root", "top.txt"), link)
	failing := pathsOver(failingDB{s.r})
	if _, err := failing.linkShown(link); !errors.Is(err, errRead) {
		t.Errorf("linkShown over a failing read: %v, want the failure", err)
	}
	if _, err := failing.within("root", "top"); !errors.Is(err, errRead) {
		t.Errorf("within over a failing read: %v, want the failure", err)
	}
	if _, err := pathsOver(failingDB{s.r}).entries([]stored.Item{link}); !errors.Is(err, errRead) {
		t.Errorf("entries over a failing read: %v, want the failure", err)
	}
	if shown, err := pathsOf(s).linkShown(shortcut("s2", "root", "to none", "none")); shown || err != nil {
		t.Errorf("a shortcut to no row: shown %v, err %v; want it out of sight", shown, err)
	}
	entries, err := pathsOf(s).entries([]stored.Item{shortcut("s2", "root", "to none", "none")})
	if err != nil || len(entries) != 1 || entries[0].Link != "" {
		t.Errorf("the listing of a shortcut to no row: %+v, %v; want it with no link", entries, err)
	}
}
