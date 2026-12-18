package database

import (
	"maps"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func shortcut(id, parent, name, target string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindShortcut, Mime: drivekinds.MimeShortcut, Name: name, Parent: parent,
		ShortcutTarget: target}
}

func TestShortcutBesideItsTargetUnderOneName(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	target := file("t1", "root", "Report")
	target.Ctime = time.Unix(1, 0)
	link := shortcut("s1", "root", "Report", "t1")
	link.Ctime = time.Unix(2, 0)
	mustPut(t, s, target, link)
	kids, err := s.Children("root")
	if err != nil {
		t.Fatal(err)
	}
	if len(kids) != 2 || kids[0].Display != "Report" || kids[1].Display != "Report (1)" {
		t.Fatalf("the folder lists %+v, want the file and its shortcut", kids)
	}
}

func TestListingGivesShortcutsTheirLinks(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	at := func(it stored.Item, sec int64) stored.Item {
		it.Ctime = time.Unix(sec, 0)
		return it
	}
	gone := file("gone", "deep", "gone.txt")
	gone.Trashed = true
	mustPut(t, s,
		dir("links", "root", "links"),
		dir("a", "root", "a"),
		dir("deep", "a", "deep"),
		file("top", "root", "top.txt"),
		file("near", "links", "near.txt"),
		at(file("one", "deep", "same.txt"), 1),
		at(file("two", "deep", "same.txt"), 2),
		gone,
		shortcut("s-top", "links", "to top", "top"),
		shortcut("s-near", "links", "to near", "near"),
		shortcut("s-dir", "links", "to deep", "deep"),
		shortcut("s-one", "links", "to one", "one"),
		shortcut("s-two", "links", "to two", "two"),
		shortcut("s-gone", "links", "to gone", "gone"),
		shortcut("s-none", "links", "to none", "nowhere"),
		shortcut("s-link", "links", "to link", "s-top"),
	)
	want := map[string]string{
		"near.txt": "",
		"to top":   "../top.txt",
		"to near":  "near.txt",
		"to deep":  "../a/deep",
		"to one":   "../a/deep/same.txt",
		"to two":   "../a/deep/same (1).txt",
	}
	kids, err := s.Children("links")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, k := range kids {
		got[k.Display] = k.Link
		if k.Kind != drivekinds.KindShortcut {
			continue
		}
		if link, err := s.Link(k.Item); err != nil || link != k.Link {
			t.Errorf("%s: the listing gives the link %q, asked alone it is %q, %v", k.Display, k.Link, link, err)
		}
	}
	if !maps.Equal(got, want) {
		t.Fatalf("the listing gives\n%v, want\n%v", got, want)
	}
}

func TestFoldersAboveThemselvesAreNotShown(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, dir("a", "b", "a"), dir("b", "a", "b"), file("f", "a", "f.txt"), shortcut("s", "root", "to f", "f"))
	if p, err := s.Path("f"); err == nil {
		t.Fatalf("a file under a loop of folders has the path %q", p)
	}
	if kids, err := s.Children("root"); err != nil || len(kids) != 0 {
		t.Fatalf("the root lists %+v, %v, want nothing", kids, err)
	}
}

func TestListingIsOfOneStateOfTheDatabase(t *testing.T) {
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, dir("links", "root", "links"), file("top", "root", "top.txt"), shortcut("s-top", "links", "to top",
		"top"))
	between := func() {
		betweenReads(s, nil)
		if _, err := s.Visible().ApplyChanges([]stored.Change{{ID: "top", Removed: true}}, "t2", keepNone{}); err != nil {
			t.Error(err)
		}
	}
	betweenReads(s, between)
	kids, err := s.Children("links")
	if err != nil {
		t.Fatal(err)
	}
	if len(kids) != 1 || kids[0].Link != "../top.txt" {
		t.Fatalf("the listing a removal landed in the middle of gives %+v, want the shortcut with its link", kids)
	}
	if kids, err := s.Children("links"); err != nil || len(kids) != 0 {
		t.Fatalf("the listing after the removal gives %+v, %v", kids, err)
	}
}
