package sharedwithme

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func openTest(t *testing.T) (*database.Store, *List) {
	t.Helper()
	s, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.SetState(statekeys.RootID, "root"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTop("root", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	l, err := Open(s)
	if err != nil {
		t.Fatal(err)
	}
	return s, l
}

func mustPut(t *testing.T, s *database.Store, items ...stored.Item) {
	t.Helper()
	if err := s.PutItems(items); err != nil {
		t.Fatal(err)
	}
}

func dir(id, parent, name string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindDir, Mime: drivekinds.MimeFolder, Name: name, Parent: parent}
}

func file(id, parent, name string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: name, Parent: parent}
}

func countOfShared(t *testing.T, s *database.Store) int64 {
	t.Helper()
	n, err := sharedChanges(s.Read())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func sharedWithAPlan(t *testing.T) (s *database.Store, l *List, plan, mine, target stored.Item) {
	t.Helper()
	s, l = openTest(t)
	project := dir("p", drivekinds.SharedWithMeID, "Project")
	project.Shared = true
	plan = file("f", "p", "plan.txt")
	plan.Shared = true
	link := stored.Item{ID: "l", Kind: drivekinds.KindShortcut, Mime: drivekinds.MimeShortcut, Name: "l",
		Parent:         drivekinds.SharedWithMeID,
		ShortcutTarget: "t", Shared: true}
	mine = dir("m", "root", "Mine")
	target = file("t", "m", "t.txt")
	mustPut(t, s, project, plan, mine, target, link)
	return s, l, plan, mine, target
}

func TestOnlyTheRowsOfSharedWithMeChangeItsList(t *testing.T) {
	t.Parallel()
	s, l, plan, mine, target := sharedWithAPlan(t)
	if _, err := l.Lookup(s, "plan.txt"); err != nil {
		t.Fatal(err)
	}
	step := func(what string, moves bool, items ...stored.Item) {
		t.Helper()
		was := countOfShared(t, s)
		mustPut(t, s, items...)
		if moved := countOfShared(t, s) != was; moved != moves {
			t.Fatalf("%s moves the count: %v, want %v", what, moved, moves)
		}
	}
	written := file("w", "m", "w.txt")
	step("a file made outside the collection", false, written)
	written.Size = 10
	step("a file written outside the collection", false, written)
	mine.Name = "Mine 2"
	step("a folder renamed", false, mine)
	plan.Size, plan.Rev = 5, "r2"
	step("an item of the collection written", false, plan)
	if it, err := l.Lookup(s, "plan.txt"); err != nil || it.Size != 5 {
		t.Fatalf("the second name after the write has the size %d, %v; want 5", it.Size, err)
	}
	plan.Name = "plan-r.txt"
	step("an item of the collection renamed", true, plan)
	if _, err := l.Lookup(s, "plan.txt"); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("the old second name after the rename: %v", err)
	}
	if _, err := l.Lookup(s, "plan-r.txt"); err != nil {
		t.Fatalf("the new second name after the rename: %v", err)
	}
	target.Trashed = true
	step("the target of a shortcut of the collection trashed", true, target)
	mine.Parent = "p"
	step("a folder moved, which goes to the changes of folders", false, mine)
	other := file("o", "m", "other.txt")
	other.Shared = true
	step("an item come into the collection", true, other)
}

func sharedNames(t *testing.T, s *database.Store, l *List) map[string]int64 {
	t.Helper()
	entries, err := l.Children(s)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, e := range entries {
		out[e.Display] = e.Size
	}
	return out
}

func TestTheListingOfSharedWithMeIsOfTheRowsNow(t *testing.T) {
	t.Parallel()
	s, l, plan, _, _ := sharedWithAPlan(t)
	if got := sharedNames(t, s, l); got["plan.txt"] != 0 || len(got) != 3 {
		t.Fatalf("Shared with me lists %v", got)
	}
	plan.Size = 7
	mustPut(t, s, plan)
	if got := sharedNames(t, s, l)["plan.txt"]; got != 7 {
		t.Fatalf("the listing shows the size %d of the written file, want 7", got)
	}
	plan.Name = "plan-r.txt"
	other := file("o", "p", "other.txt")
	other.Shared = true
	mustPut(t, s, plan, other)
	got := sharedNames(t, s, l)
	if _, old := got["plan.txt"]; old || got["plan-r.txt"] != 7 {
		t.Fatalf("after the rename Shared with me lists %v", got)
	}
	if _, ok := got["other.txt"]; !ok {
		t.Fatalf("the item come into the collection is not listed: %v", got)
	}
}

func TestAFolderAboveTheCollectionAloneMakesTheListAnew(t *testing.T) {
	t.Parallel()
	s, l := openTest(t)
	mine := dir("m", "root", "Mine")
	kept := file("k", "m", "kept.txt")
	kept.Shared = true
	mustPut(t, s, mine, kept)
	if _, err := l.Lookup(s, "kept.txt"); err != nil {
		t.Fatal(err)
	}
	made := func() *stored.Item { return &l.entries[0] }
	was := made()
	other := dir("o", "root", "Copy")
	mustPut(t, s, other, dir("o2", "o", "Sub"))
	other.Trashed = true
	mustPut(t, s, other)
	if _, err := l.Lookup(s, "kept.txt"); err != nil || made() != was {
		t.Fatalf("after folders outside the collection the list was made anew: %v", err)
	}
	mine.Trashed = true
	mustPut(t, s, mine)
	if _, err := l.Lookup(s, "kept.txt"); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("the item of a folder put in the trash shows: %v", err)
	}
}

func TestAListThatMissedChangesOfFoldersIsMadeAnew(t *testing.T) {
	t.Parallel()
	s, l := openTest(t)
	mine := dir("m", "root", "Mine")
	kept := file("k", "m", "kept.txt")
	kept.Shared = true
	mustPut(t, s, mine, kept)
	if _, err := l.Lookup(s, "kept.txt"); err != nil {
		t.Fatal(err)
	}

	const journal = 16
	l.kept = journal
	if err := l.count(s); err != nil {
		t.Fatal(err)
	}
	was := &l.entries[0]
	more := make([]stored.Item, 0, journal+1)
	for i := range journal + 1 {
		more = append(more, dir(fmt.Sprintf("d%d", i), "root", fmt.Sprintf("D%d", i)))
	}
	mustPut(t, s, more...)
	if _, err := l.Lookup(s, "kept.txt"); err != nil || &l.entries[0] == was {
		t.Fatalf("a list that missed changes was kept: %v", err)
	}
}
