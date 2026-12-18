package mountcheck

import (
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type hung struct {
	looks   *atomic.Int32
	release chan struct{}
	moved   bool
}

func (h hung) Same(string, uint64, uint64) bool {
	h.looks.Add(1)
	<-h.release
	return !h.moved
}

func TestAPathThatDoesNotAnswerIsLookedAtOnce(t *testing.T) {
	t.Parallel()
	h := hung{looks: new(atomic.Int32), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(h.release) })
	t.Cleanup(release)
	var c Checker
	places := []Place{{Name: "/nfs/place", Dev: 1, Ino: 3}}
	for i := range 2 {
		if moved, ok := c.Moved(places, h, time.Millisecond, nil, slog.New(slog.DiscardHandler)); !ok || len(moved) != 0 {
			t.Fatalf("a check told %v, %v", moved, ok)
		}

		for i == 0 && h.looks.Load() == 0 {
			runtime.Gosched()
		}
	}
	if n := h.looks.Load(); n != 1 {
		t.Fatalf("the path was looked at %d times while it hung, want once", n)
	}
	release()
	for c.lookingAt(places[0]) {
		runtime.Gosched()
	}
	if _, ok := c.Moved(places, h, time.Second, nil, slog.New(slog.DiscardHandler)); !ok || h.looks.Load() != 2 {
		t.Fatalf("the place was not looked at again once its path answered: %d looks", h.looks.Load())
	}
}

func (c *Checker) lookingAt(p Place) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.looking[p]
}

func TestAPathThatAnswersLateIsGivenByTheNextCheck(t *testing.T) {
	t.Parallel()
	h := hung{looks: new(atomic.Int32), release: make(chan struct{}), moved: true}
	var c Checker
	places := []Place{{Name: "/nfs/place", Dev: 1, Ino: 3}}
	if moved, ok := c.Moved(places, h, time.Millisecond, nil, slog.New(slog.DiscardHandler)); !ok || len(moved) != 0 {
		t.Fatalf("a check told %v, %v", moved, ok)
	}
	close(h.release)
	for c.lookingAt(places[0]) {
		runtime.Gosched()
	}
	moved, ok := c.Moved(nil, h, time.Second, nil, slog.New(slog.DiscardHandler))
	if !ok || len(moved) != 1 || moved[0] != places[0] {
		t.Fatalf("the check after the late answer told %v, %v", moved, ok)
	}
}
