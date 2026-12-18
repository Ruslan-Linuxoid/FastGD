package filetree

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func planOf(t *testing.T, s Tree, query string, args ...any) string {
	t.Helper()
	rows, err := s.s.Read().Query(`EXPLAIN QUERY PLAN `+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return plan.String()
}

func TestHeightReadsTheIndexOfFolders(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	if drivekinds.KindDir != 1 {
		t.Errorf("a folder is of the kind %d, and heightOf and the index items_dirs name the kind 1", drivekinds.KindDir)
	}
	if plan := planOf(t, s, heightOf, "d", 10); !strings.Contains(plan, "INDEX items_dirs") {
		t.Errorf("the folders below a folder are found by\n%s", plan)
	}
}

func TestHeight(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, dir("a", "root", "a"), dir("b", "a", "b"), dir("c", "b", "c"),
		stored.Item{ID: "f", Name: "f", Parent: "c"})
	for folder, want := range map[string]int{"a": 2, "b": 1, "c": 0} {
		if h, err := s.Height(folder, 100); err != nil || h != want {
			t.Errorf("the folder %s holds %d levels of folders, %v; want %d", folder, h, err, want)
		}
	}
}

func TestChildCountStopsAtTheLimit(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	items := make([]stored.Item, 0, 6)
	items = append(items, dir("d", "root", "d"))
	for i := range 5 {
		items = append(items, stored.Item{ID: fmt.Sprint("f", i), Name: fmt.Sprint("f", i), Parent: "d"})
	}
	mustPut(t, s, items...)
	for limit, want := range map[int]int{3: 3, 5: 5, 10: 5} {
		if n, err := s.ChildCount("d", limit); err != nil || n != want {
			t.Errorf("counted to %d: %d items, %v; want %d", limit, n, err, want)
		}
	}
}

const (
	shortcutGroups    = 50
	shortcutFolders   = 2500
	shortcutPerFolder = 200
	shortcutLinks     = 1000
)

func BenchmarkShortcuts(b *testing.B) {
	s := openTest(b)
	setRoot(b, s)
	seedShortcutsDatabase(b, s)
	b.Run("ShortcutsTo", func(b *testing.B) { benchShortcutsTo(b, s) })
	b.Run("Children", func(b *testing.B) { benchChildrenOfShortcuts(b, s) })
}

func seedShortcutsDatabase(tb testing.TB, s Tree) {
	tb.Helper()
	var batch []stored.Item
	for g := range shortcutGroups {
		batch = append(batch, dir(fmt.Sprintf("g%02d", g), "root", fmt.Sprintf("group %02d", g)))
	}
	mustPut(tb, s, batch...)
	for d := range shortcutFolders {
		did := fmt.Sprintf("d%05d", d)
		batch = append(batch[:0], dir(did, fmt.Sprintf("g%02d", d%shortcutGroups), did))
		for f := range shortcutPerFolder {
			batch = append(batch, file(fmt.Sprintf("f%05d_%03d", d, f), did, fmt.Sprintf("file %03d.jpg", f)))
		}
		mustPut(tb, s, batch...)
	}

	batch = append(batch[:0], dir("links", "root", "links"))
	for l := range shortcutLinks {
		batch = append(batch, shortcut(fmt.Sprintf("s%05d", l), "links", fmt.Sprintf("link %04d", l),
			fmt.Sprintf("f%05d_%03d", l, l%shortcutPerFolder)))
	}
	mustPut(tb, s, batch...)
}

func benchShortcutsTo(b *testing.B, s Tree) {
	b.Helper()
	n := 0
	for b.Loop() {
		sc, err := s.ShortcutsTo(fmt.Sprintf("f%05d_%03d", n%shortcutLinks, n%shortcutLinks%shortcutPerFolder))
		if err != nil || len(sc) != 1 {
			b.Fatalf("ShortcutsTo: %d, %v", len(sc), err)
		}
		n++
	}
	if per := b.Elapsed() / time.Duration(n); per >= time.Millisecond {
		b.Fatalf("the shortcuts to one of 500000 items take %v, want under 1ms", per)
	}
}

func benchChildrenOfShortcuts(b *testing.B, s Tree) {
	b.Helper()
	n := 0
	for b.Loop() {
		kids, err := s.s.Children("links")
		if err != nil || len(kids) != shortcutLinks {
			b.Fatalf("Children: %d, %v", len(kids), err)
		}
		n++
	}
	if per := b.Elapsed() / time.Duration(n); per >= 100*time.Millisecond {
		b.Fatalf("listing 1000 shortcuts among 500000 items takes %v, want under 100ms", per)
	}
}

func TestShortcutsToReadsTheIndexOfTargets(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	rows, err := s.s.Read().Query(`EXPLAIN QUERY PLAN SELECT id, name, mtime FROM items WHERE `+shortcutsTo,
		"t1", drivekinds.KindShortcut)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.String(), "USING INDEX items_target") {
		t.Fatalf("the shortcuts to an item are found by\n%s", plan.String())
	}
}
