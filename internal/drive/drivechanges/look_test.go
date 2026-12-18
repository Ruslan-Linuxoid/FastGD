package drivechanges_test

import (
	"errors"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var errNoName = errors.New("no such name in the mount")

func (s *stand) children(id string) []stored.Entry {
	s.t.Helper()
	entries, err := s.store.Children(id)
	if err != nil {
		s.t.Fatal(err)
	}
	return entries
}

func (s *stand) at(path string) (stored.Item, error) {
	s.t.Helper()
	root, _, err := s.store.GetState(statekeys.RootID)
	if err != nil {
		s.t.Fatal(err)
	}
	it, err := s.store.ByID(root)
	if err != nil {
		s.t.Fatal(err)
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" {
			continue
		}
		found := false
		for _, e := range s.children(it.ID) {
			if e.Display == part {
				it, found = e.Item, true
				break
			}
		}
		if !found {
			return stored.Item{}, errNoName
		}
	}
	return it, nil
}

func (s *stand) mustAt(path string) stored.Item {
	s.t.Helper()
	it, err := s.at(path)
	if err != nil {
		s.t.Fatalf("%s: %v", path, err)
	}
	return it
}

func (s *stand) names(path string) []string {
	s.t.Helper()
	entries := s.children(s.mustAt(path).ID)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Display)
	}
	return out
}
