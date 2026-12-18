package diskio

import (
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

var errDisk = errors.New("the disk failed")

func until(g *gate, ok func() bool) {
	for {
		g.mu.Lock()
		done := ok()
		g.mu.Unlock()
		if done {
			return
		}
		runtime.Gosched()
	}
}

func TestTheSyncsOfAFileThatWaitTogetherGoAsOne(t *testing.T) {
	t.Parallel()
	g := newGate(2)
	g.take(Program)
	g.take(Program)
	k := file{dev: 1, ino: 2}
	var calls atomic.Int32
	const waiters = 8
	errs := make(chan error, waiters)
	for range waiters {
		go func() {
			errs <- g.syncFile(k, Program, func() error {
				calls.Add(1)
				return errDisk
			})
		}()
	}
	until(g, func() bool { return g.syncs[k] != nil && g.syncs[k].next != nil && g.syncs[k].next.joined == waiters })
	g.give()
	for range waiters {
		if err := <-errs; !errors.Is(err, errDisk) {
			t.Fatalf("a sync that waited got %v, want the failure of the one call", err)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d syncs of one file that waited together made %d calls, want 1", waiters, n)
	}
}

func TestASyncThatComesWhileOneRunsWaitsForTheNext(t *testing.T) {
	t.Parallel()
	g := newGate(2)
	k := file{dev: 1, ino: 2}
	var calls atomic.Int32
	running, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- g.syncFile(k, Program, func() error {
			calls.Add(1)
			close(running)
			<-release
			return nil
		})
	}()
	<-running
	second := make(chan error, 1)
	go func() {
		second <- g.syncFile(k, Program, func() error {
			calls.Add(1)
			return nil
		})
	}()
	until(g, func() bool { return g.syncs[k].next != nil && g.syncs[k].next.joined == 1 })
	close(release)
	if err := errors.Join(<-first, <-second); err != nil {
		t.Fatal(err)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("a sync that came while one ran made %d calls in all, want 2", n)
	}
}

func TestAProgramsCallGoesBeforeBackgroundWork(t *testing.T) {
	t.Parallel()
	g := newGate(2)
	g.take(Background)
	g.mu.Lock()
	fits := g.fits(Background)
	g.mu.Unlock()
	if fits {
		t.Fatal("background work takes the last slot of the disk")
	}
	g.take(Program)
	var mu sync.Mutex
	var order []Who
	var wg sync.WaitGroup
	for _, who := range []Who{Background, Program} {
		wg.Go(func() {
			_ = g.run(who, func() error {
				mu.Lock()
				order = append(order, who)
				mu.Unlock()
				return nil
			})
		})
		until(g, func() bool { return len(g.waiting[who]) == 1 })
	}
	g.give()
	g.give()
	wg.Wait()
	if !slices.Equal(order, []Who{Program, Background}) {
		t.Fatalf("the calls went in the order %v, want the program's first", order)
	}
}
