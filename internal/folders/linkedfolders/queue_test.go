package linkedfolders_test

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestAddsAtNestedPlacesAtOnceLetOneIn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := newStand(t)
		b := &hangingBinder{entered: make(chan struct{}, 2), free: make(chan struct{})}
		m := s.manager(t, true, b)
		outer := s.place("work")
		if err := os.Mkdir(outer, 0o750); err != nil {
			t.Fatal(err)
		}
		b.hang.Store(true)
		added := make(chan error, 2)
		add := func(path, target string) {
			go func() {
				_, err := m.Add(t.Context(), path, target, folderlist.Stream, false)
				added <- err
			}()
		}
		add("My Drive/Work", outer)
		<-b.entered
		add("My Drive/Work/Docs", filepath.Join(outer, "docs"))

		select {
		case <-b.entered:
		case <-time.After(time.Second):
		}
		close(b.free)
		first, second := <-added, <-added
		if (first == nil) == (second == nil) || !errors.Is(cmp.Or(first, second), folderlist.ErrPlaceTaken) {
			t.Fatalf("the adds gave %v and %v, want one in and one refused for its place", first, second)
		}
		if rows, err := folderlist.Load(s.dir); err != nil || len(rows) != 1 {
			t.Fatalf("the list holds %+v, %v; want one row", rows, err)
		}
	})
}

func TestACalledOffAddThatWaitsDoesNothing(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.q = actionqueue.New()
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	pass, err := s.q.Acquire(t.Context(), false, actionqueue.CopyPass, actionqueue.Place(s.place("work")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	added := make(chan error, 1)
	go func() {
		_, err := m.Add(ctx, "My Drive/Work", s.place("work"), folderlist.Stream, false)
		added <- err
	}()
	cancel()
	err = <-added
	pass.Done()
	if !errors.Is(err, context.Canceled) || len(b.bound) != 0 {
		t.Fatalf("a called off add gave %v and bound %v", err, b.bound)
	}
	if rows, err := folderlist.Load(s.dir); err != nil || len(rows) != 0 {
		t.Fatalf("the list holds %+v, %v; want none", rows, err)
	}
}
