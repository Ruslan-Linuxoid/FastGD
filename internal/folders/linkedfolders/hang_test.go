package linkedfolders_test

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type hangingBinder struct {
	fakeBinder

	hang          atomic.Bool
	entered, free chan struct{}
}

func (b *hangingBinder) Bind(source, target string) error {
	if b.hang.Load() {
		b.entered <- struct{}{}
		<-b.free
	}
	return b.fakeBinder.Bind(source, target)
}

func TestAHangingHelperLeavesTheListAnswering(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := newStand(t)
		b := &hangingBinder{entered: make(chan struct{}, 1), free: make(chan struct{})}
		m := s.manager(t, true, b)
		if _, err := m.Add(t.Context(), "My Drive/Work", s.place("work"), folderlist.Stream, false); err != nil {
			t.Fatal(err)
		}

		b.hang.Store(true)
		ticked := make(chan struct{})
		go func() {
			defer close(ticked)
			m.Tick(t.Context())
		}()
		<-b.entered
		listed := make(chan error, 1)
		go func() {
			_, err := m.List(t.Context())
			listed <- err
		}()
		select {
		case err := <-listed:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("mount list hangs while the helper does")
		}
		close(b.free)
		<-ticked
	})
}
