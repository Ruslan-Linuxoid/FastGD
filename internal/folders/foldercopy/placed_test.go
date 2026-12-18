package foldercopy

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type placedThenChanged struct {
	StepTaker

	left, now roothelper.LocalEntry
	md5       string
}

func (s placedThenChanged) PlaceFile(req roothelper.CopyStep) (roothelper.LocalEntry, error) {
	left := s.left
	left.Rel = req.Rel
	return left, nil
}

func (s placedThenChanged) List(string, string) ([]roothelper.LocalEntry, error) {
	return []roothelper.LocalEntry{s.now}, nil
}

func (s placedThenChanged) Sum(string, string, string) (string, error) { return s.md5, nil }

func TestADownloadKeepsTheFileAsItsCopyLeftIt(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	row := folderlist.Row{Mode: folderlist.Download, Target: "/srv/place", State: folderlist.Bound}
	if err := list.Append(row); err != nil {
		t.Fatal(err)
	}
	mtime := time.Unix(0, 1)
	steps := placedThenChanged{left: roothelper.LocalEntry{Size: 4, Mtime: 1, Ctime: 2, Ino: 3},
		now: roothelper.LocalEntry{Rel: "edited.txt", Size: 4, Mtime: 1, Ctime: 9, Ino: 3}, md5: md5B}
	d := folderlist.CopyEntry{Path: "edited.txt", ID: "e", MD5: md5A, Version: md5A, Size: 4, Mtime: mtime}
	p := &pass{ctx: t.Context(), m: New(list, steps, nil, nil), row: row, had: map[string]kept{}, now: map[string]kept{},
		tree: []folderlist.CopyEntry{d}, drive: map[string]folderlist.CopyEntry{d.Path: d},
		local: map[string]roothelper.LocalEntry{}}
	p.run(func() error { return nil })
	had, err := loadKept(list.Dir(), row, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := had["edited.txt"].seen; got != seenOf(steps.left) {
		t.Fatalf("the download keeps the file as %+v, want %+v, as its copy left it", got, seenOf(steps.left))
	}
	holds, err := New(list, steps, nil, nil).Holds(row, "/mnt/Docs")
	if err != nil {
		t.Fatal(err)
	}
	if held, _ := holds(steps.now); held {
		t.Error("a change of the owner right after the copy is taken off the place on the way to a stream")
	}
}
