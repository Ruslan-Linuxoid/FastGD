package linkedfolders_test

import (
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

type switchRace struct {
	mounted atomic.Bool
	hang    atomic.Bool
	step    atomic.Value

	entered  chan struct{}
	free     chan struct{}
	freeOnce sync.Once
	bound    chan struct{}
	checked  chan struct{}
	checkOne sync.Once
}

func (z *switchRace) release() { z.freeOnce.Do(func() { close(z.free) }) }

type switchBinder struct{ z *switchRace }

func (b switchBinder) Bind(_, _ string) error {
	if b.z.hang.CompareAndSwap(true, false) {
		b.z.entered <- struct{}{}
		<-b.z.free
		b.z.mounted.Store(true)
		b.z.bound <- struct{}{}
		return nil
	}
	b.z.mounted.Store(true)
	return nil
}

func (b switchBinder) BindOver(s, t string) error { return b.Bind(s, t) }

func (b switchBinder) Unbind(string) error {
	if s, _ := b.z.step.Load().(string); s == "checking" {

		select {
		case <-b.z.checked:
		case <-time.After(time.Second):
		}
	}
	b.z.mounted.Store(false)
	return nil
}

type switchMounts struct{ z *switchRace }

func (m switchMounts) IsOurs(string) bool { return m.z.mounted.Load() }

func (switchMounts) Top(string) (mounttable.Mount, error) {
	return mounttable.Mount{Dev: 1, Root: "/", Type: mounttable.MountType}, nil
}

type switchSteps struct {
	foldercopy.StepTaker

	z *switchRace
}

func (s switchSteps) Check(root, _ string) (int64, string, error) {
	defer s.z.checkOne.Do(func() { close(s.z.checked) })
	if s.z.mounted.Load() {
		return 0, "", errors.New("the place holds a binding of the mount")
	}
	return 1 << 40, root, nil
}

type switchJournal struct{ z *switchRace }

func (j switchJournal) SwitchStep(_, step string) error {
	j.z.step.Store(step)
	if step == "checking" {
		select {
		case <-j.z.entered:
		default:
			return nil
		}

		j.z.release()
		<-j.z.bound
	}
	return nil
}
func (switchJournal) SwitchDone(string, folderlist.Mode) error { return nil }
func (switchJournal) Switches() ([]rootfiles.Switch, error)    { return nil, nil }

func switchManager(t *testing.T, s *stand, z *switchRace) (*linkedfolders.Manager, string) {
	t.Helper()
	m := linkedfolders.New(linkedfolders.Options{Dir: s.dir, MountPoint: s.mnt, Root: true, Helper: switchBinder{z},
		Steps: switchSteps{z: z}, Mounts: switchMounts{z}, Journal: switchJournal{z}, Log: slog.New(slog.DiscardHandler)})
	if err := m.Start(t.Context(), s.env.FS); err != nil {
		t.Fatal(err)
	}
	place := s.place("work")
	if _, err := m.Add(t.Context(), "My Drive/Work", place, folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	return m, place
}

func changeEnds(z *switchRace, changed <-chan error) error {
	select {
	case err := <-changed:
		return err
	case <-time.After(time.Second):
		select {
		case <-z.entered:
		default:
		}
		z.release()
		<-z.bound
		return <-changed
	}
}

func TestAWatchBesideAChangeIntoACopyLetsItEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStand(t)
		z := &switchRace{entered: make(chan struct{}, 1), free: make(chan struct{}), bound: make(chan struct{}, 1),
			checked: make(chan struct{})}
		z.step.Store("")
		m, place := switchManager(t, s, z)

		z.mounted.Store(false)
		z.hang.Store(true)
		ticked := make(chan struct{})
		go func() {
			defer close(ticked)
			m.Tick(t.Context())
		}()
		select {
		case <-z.entered:
			z.entered <- struct{}{}
		case <-time.After(5 * time.Second):
			t.Fatal("scenario not built: the watch did not bind")
		}
		changed := make(chan error, 1)
		go func() {
			_, err := m.SetMode(t.Context(), place, folderlist.Download)
			changed <- err
		}()
		err := changeEnds(z, changed)
		<-ticked
		if err != nil {
			t.Fatalf("a change into a copy beside a look of the watch refused: %v", err)
		}
		if rows, err := folderlist.Load(s.dir); err != nil || len(rows) != 1 || rows[0].Mode != folderlist.Download {
			t.Fatalf("the list holds %+v, %v; want the place a copy", rows, err)
		}
	})
}
