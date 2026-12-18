package linkedfolders_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func TestMountRemoveUnbinds(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	if _, err := m.Add(t.Context(), "My Drive/Work", s.place("work"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	s.everywhere = true
	if err := m.Remove(t.Context(), s.place("work")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.unbound, []string{s.place("work")}) {
		t.Fatalf("the helper unbound %q", b.unbound)
	}
	requireRows(t, s.dir)
}

func TestABindingThatDoesNotComeUndoneIsNotIgnoredYet(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	s.everywhere = true
	b.unbindErr = errors.New("busy")
	s.env.Emu.Update(s.docs, func(f *driveemulator.File) { f.Trashed = true })
	poll(t, s.env)
	m.Tick(t.Context())
	if len(b.unbound) != 1 {
		t.Fatalf("the helper was asked to unbind %q", b.unbound)
	}
	requireRows(t, s.dir, folderlist.Row{Folder: s.docs, Target: s.place("docs"), State: folderlist.Bound})
	b.unbindErr = nil
	m.Tick(t.Context())
	requireRows(t, s.dir, folderlist.Row{Folder: s.docs, Target: s.place("docs"), State: folderlist.Ignored,
		Reason: filesystem.GoneTrash})
}

func TestMountRemoveTakesOffPendingAndIgnoredRows(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	waiting := s.manager(t, true, nil)
	if _, err := waiting.Add(t.Context(), "My Drive/Work", s.place("work"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	if err := waiting.Remove(t.Context(), s.place("work")); err != nil {
		t.Fatal(err)
	}
	requireRows(t, s.dir)

	b := &fakeBinder{}
	m := s.manager(t, true, b)
	if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	s.env.Emu.Delete(s.docs)
	poll(t, s.env)
	m.Tick(t.Context())
	requireRows(t, s.dir, folderlist.Row{Folder: s.docs, Target: s.place("docs"), State: folderlist.Ignored,
		Reason: filesystem.GoneDeleted})
	s.everywhere = true
	if err := m.Remove(t.Context(), s.place("docs")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.unbound, []string{s.place("docs")}) {
		t.Fatalf("the helper unbound %q", b.unbound)
	}
	requireRows(t, s.dir)
}
