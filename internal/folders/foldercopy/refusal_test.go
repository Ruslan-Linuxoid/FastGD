package foldercopy

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func TestTheCopiesTellARefusalByItsCode(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	m := New(list, nil, nil, nil)
	m.Failed("/coded", "", "copy", roothelper.Refusal("other words", roothelper.CodeNotApproved))
	m.Failed("/worded", "", "copy", errors.New(folderlist.ErrNotApproved.Error()))
	if got := m.RefusedFor("/coded"); got != "other words" {
		t.Errorf("a refusal with the code is kept as %q", got)
	}
	if got := m.RefusedFor("/worded"); got != "" {
		t.Errorf("the words of a refusal without its code are kept as %q", got)
	}

	m.Forget("/coded")
	if got := m.RefusedFor("/coded"); got != "" {
		t.Errorf("the refusal of a place taken off the list is kept as %q", got)
	}
	if !m.Refuses(roothelper.Refusal("other words", roothelper.CodePlaceTaken)) || !m.Refuses(ErrNoRoom) {
		t.Error("a place taken, or a disk without room, does not refuse a copy")
	}
	if m.Refuses(errors.New(folderlist.ErrPlaceTaken.Error())) {
		t.Error("the words of a place taken without the code refuse a copy")
	}
}

func TestARefusalToldAgainIsKept(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	row := folderlist.Row{Mode: folderlist.Download, Target: "/srv/place", State: folderlist.Bound}
	if err := list.Append(row); err != nil {
		t.Fatal(err)
	}
	m := New(list, nil, nil, nil)
	refusal := roothelper.Refusal("not approved", roothelper.CodeNotApproved)
	m.Failed(row.Target, "a.txt", "copy a.txt", refusal)
	m.keepState(row, "write", func() error { return nil })
	if got := m.RefusedFor(row.Target); got != "" {
		t.Fatalf("a pass that went through keeps the refusal %q", got)
	}
	m.Failed(row.Target, "a.txt", "copy a.txt", refusal)
	if got := m.RefusedFor(row.Target); got != "not approved" {
		t.Errorf("a refusal told again is kept as %q", got)
	}
}
