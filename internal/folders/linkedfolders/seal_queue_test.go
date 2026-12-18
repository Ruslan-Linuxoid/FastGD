package linkedfolders_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestARemoveWaitsForTheSealOfItsPlace(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := newStand(t)
		s.q = actionqueue.New()
		m := s.manager(t, true, &fakeBinder{})
		place := s.place("work")
		if _, err := m.Add(t.Context(), "My Drive/Work", place, folderlist.Stream, false); err != nil {
			t.Fatal(err)
		}
		seal, err := s.q.Acquire(t.Context(), true, actionqueue.SealMark, actionqueue.Place(place))
		if err != nil {
			t.Fatal(err)
		}
		defer seal.Done()
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		if err := m.Remove(ctx, place); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a remove beside a seal of its place gave %v", err)
		}
		if rows, err := folderlist.Load(s.dir); err != nil || len(rows) != 1 {
			t.Fatalf("the list holds %+v, %v; want the row", rows, err)
		}
	})
}

func TestASealAnswersWhileTheHelperHangs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := newStand(t)
		b := &hangingBinder{entered: make(chan struct{}, 1), free: make(chan struct{})}
		m := s.manager(t, true, b)
		for path, place := range map[string]string{"My Drive/Work": s.place("work"), "My Drive/Work/Docs": s.place("docs")} {
			if _, err := m.Add(t.Context(), path, place, folderlist.Stream, false); err != nil {
				t.Fatal(err)
			}
		}

		b.hang.Store(true)
		ticked := make(chan struct{})
		go func() {
			defer close(ticked)
			m.Tick(t.Context())
		}()
		<-b.entered
		sealed := make(chan error, 1)
		go func() { sealed <- m.SetSealed(t.Context(), s.place("docs"), true) }()
		select {
		case err := <-sealed:
			if err == nil || !strings.Contains(err.Error(), "key of sealed files") {
				t.Fatalf("a seal gave %v, want the refusal for the key", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("mount seal hangs while the helper does")
		}
		close(b.free)
		<-ticked
	})
}
