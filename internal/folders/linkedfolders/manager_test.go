package linkedfolders_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type fakeBinder struct {
	bound   [][2]string
	unbound []string

	unbindErr, bindErr error
}

func (b *fakeBinder) Bind(source, target string) error {
	b.bound = append(b.bound, [2]string{source, target})
	return b.bindErr
}

func (b *fakeBinder) BindOver(source, target string) error { return b.Bind(source, target) }

func (b *fakeBinder) Unbind(target string) error {
	b.unbound = append(b.unbound, target)
	return b.unbindErr
}

type stand struct {
	env              *testenv.Env
	work, docs       string
	dir, mnt, places string

	everywhere bool

	q *actionqueue.Queue
}

func newStand(t *testing.T) *stand {
	t.Helper()
	env := testenv.New(t)
	s := &stand{env: env, dir: t.TempDir(), mnt: t.TempDir(), places: t.TempDir()}
	s.work = env.Emu.Mkdir(env.Emu.Root(), "Work")
	s.docs = env.Emu.Mkdir(s.work, "Docs")
	env.Emu.WriteFile(s.docs, "a.txt", []byte("a"))
	env.Start()
	return s
}

type standMounts struct{ s *stand }

func (m standMounts) IsOurs(dir string) bool {
	return m.s.everywhere || mounttable.Table{}.IsOurs(dir)
}

func (s *stand) manager(t *testing.T, root bool, helper modeswitch.Binder) *linkedfolders.Manager {
	t.Helper()
	mounts := standMounts{s}
	m := linkedfolders.New(linkedfolders.Options{Dir: s.dir, MountPoint: s.mnt, Root: root, Helper: helper,
		Mounts: mounts, Log: slog.New(slog.DiscardHandler), Queue: s.q})
	if err := m.Start(t.Context(), s.env.FS); err != nil {
		t.Fatal(err)
	}
	return m
}

func (s *stand) place(name string) string { return filepath.Join(s.places, name) }

func requireRows(t *testing.T, dir string, want ...folderlist.Row) {
	t.Helper()
	got, err := folderlist.Load(dir)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("the list holds %+v, %v; want %+v", got, err, want)
	}
}

func TestAnAddedFolderIsBoundAtOnce(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	got, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false)
	if err != nil || got != linkedfolders.AddedBound {
		t.Fatalf("add: %q, %v", got, err)
	}
	if len(b.bound) != 1 || b.bound[0] != [2]string{filepath.Join(s.mnt, "My Drive/Work/Docs"), s.place("docs")} {
		t.Fatalf("the helper was asked %q", b.bound)
	}
	requireRows(t, s.dir, folderlist.Row{Folder: s.docs, Target: s.place("docs"), State: folderlist.Bound})
}

func TestARefusedStreamIsShownByTheCodeOfItsRefusal(t *testing.T) {
	t.Parallel()
	for state, refusal := range map[folderlist.State]error{
		folderlist.NotApproved: roothelper.Refusal("other words", roothelper.CodeNotApproved),
		folderlist.NotBound:    errors.New(folderlist.ErrNotApproved.Error()),
	} {
		s := newStand(t)
		b := &fakeBinder{}
		m := s.manager(t, true, b)
		if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
			t.Fatal(err)
		}
		b.bindErr = refusal
		m.Tick(t.Context())
		rows, err := m.List(t.Context())
		if err != nil || len(rows) != 1 || rows[0].State != state || rows[0].Reason != refusal.Error() {
			t.Errorf("the list shows %+v: %v, want the state %q with the words of the refusal", rows, err, state)
		}
	}
}

func TestAFolderAddedWithoutTheHelperIsBoundAtTheNextStart(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	m := s.manager(t, true, nil)
	if got, err := m.Add(t.Context(), "My Drive/Work", s.place("work"), folderlist.Stream,
		false); err != nil || got != linkedfolders.AddedPending {
		t.Fatalf("add: %q, %v", got, err)
	}
	requireRows(t, s.dir, folderlist.Row{Folder: s.work, Target: s.place("work"), State: folderlist.Pending})
	b := &fakeBinder{}
	s.manager(t, true, b)
	if len(b.bound) != 1 || b.bound[0][1] != s.place("work") {
		t.Fatalf("the next start asked the helper %q", b.bound)
	}
	requireRows(t, s.dir, folderlist.Row{Folder: s.work, Target: s.place("work"), State: folderlist.Bound})
}

func TestMountAddRefuses(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	if _, err := m.Add(t.Context(), "My Drive/Work", s.place("work"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.place("full/x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, target string }{
		{"My Drive/Work/Docs/a.txt", s.place("a")},
		{"My Drive/Work/None", s.place("none")},
		{"My Drive/Work/Docs", s.place("full")},
		{"My Drive/Work/Docs", s.place("no/such")},
		{"My Drive/Work/Docs", filepath.Join(s.mnt, "in")},
		{"My Drive/Work/Docs", s.place("work")},
		{"My Drive/Work/Docs", s.place("work/in")},
	} {
		if _, err := m.Add(t.Context(), c.path, c.target, folderlist.Stream, false); err == nil {
			t.Fatalf("%s was added at %s", c.path, c.target)
		}
	}
	unrooted := s.manager(t, false, nil)
	_, err := unrooted.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false)
	if !errors.Is(err, folderlist.ErrNoRoot) {
		t.Fatalf("a daemon without root answered %v", err)
	}
	if len(b.bound) != 1 {
		t.Fatalf("the helper was asked %q", b.bound)
	}
}

func TestABindingGoneIsBoundAgain(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	if _, err := m.Add(t.Context(), "My Drive/Work", s.place("work"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}

	m.Tick(t.Context())
	if len(b.bound) != 2 || b.bound[1][1] != s.place("work") {
		t.Fatalf("the helper was asked %q", b.bound)
	}
}

func TestAMovedFolderStaysInTheList(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	m := s.manager(t, true, &fakeBinder{})
	if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	s.env.Emu.Update(s.docs, func(f *driveemulator.File) { f.Name, f.Parents = "Papers", []string{s.env.Emu.Root()} })
	poll(t, s.env)
	m.Tick(t.Context())
	if got, err := m.List(t.Context()); err != nil || len(got) != 1 || got[0].Path != "My Drive/Papers" ||
		got[0].State != folderlist.Bound {
		t.Fatalf("the list is %+v, %v", got, err)
	}
}

func TestTheBindingOfAFolderGoneIsIgnored(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		gone func(e *driveemulator.Emulator, id string)
		why  string
	}{
		"trashed": {func(e *driveemulator.Emulator, id string) {
			e.Update(id, func(f *driveemulator.File) { f.Trashed = true })
		},
			filesystem.GoneTrash},
		"deleted": {func(e *driveemulator.Emulator, id string) { e.Delete(id) }, filesystem.GoneDeleted},
		"left My Drive": {func(e *driveemulator.Emulator, id string) {
			e.TellParentless(driveemulator.ParentlessRemoved)
			e.Update(id, func(f *driveemulator.File) { f.Parents = nil })
		}, filesystem.GoneDeleted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStand(t)
			m := s.manager(t, true, &fakeBinder{})
			if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
				t.Fatal(err)
			}
			c.gone(s.env.Emu, s.docs)
			poll(t, s.env)
			m.Tick(t.Context())
			want := folderlist.Row{Folder: s.docs, Target: s.place("docs"), State: folderlist.Ignored, Reason: c.why}
			requireRows(t, s.dir, want)
			b := &fakeBinder{}
			s.manager(t, true, b).Tick(t.Context())
			if len(b.bound) != 0 {
				t.Fatalf("the next start bound %q", b.bound)
			}
			requireRows(t, s.dir, want)
		})
	}
}

func TestMountRemoveTakesTheRowOff(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	m := s.manager(t, true, &fakeBinder{})
	if _, err := m.Add(t.Context(), "My Drive/Work", s.place("work"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(t.Context(), s.place("work")+"/"); err != nil {
		t.Fatal(err)
	}
	requireRows(t, s.dir)
	if err := m.Remove(t.Context(), s.place("work")); err == nil {
		t.Fatal("a place not in the list was removed")
	}
}

func poll(t *testing.T, env *testenv.Env) {
	t.Helper()
	if err := env.FS.PollChanges(t.Context()); err != nil {
		t.Fatal(err)
	}
}
