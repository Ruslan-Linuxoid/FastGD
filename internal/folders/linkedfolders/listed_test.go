package linkedfolders_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
)

func TestAnAddOfARowTheListKeepsAddsNoRow(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	got, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false)
	if err != nil || got != linkedfolders.AddedListed {
		t.Fatalf("the add again: %q, %v", got, err)
	}
	requireRows(t, s.dir, folderlist.Row{Folder: s.docs, Target: s.place("docs"), State: folderlist.Bound})
	for _, c := range []struct {
		path string
		mode folderlist.Mode
	}{{"My Drive/Work", folderlist.Stream}, {"My Drive/Work/Docs", folderlist.Download}} {
		if _, err := m.Add(t.Context(), c.path, s.place("docs"), c.mode, false); err == nil {
			t.Fatalf("%s was added for %s at the place of another row", c.path, c.mode.Name())
		}
	}
}
