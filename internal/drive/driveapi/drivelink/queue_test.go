package drivelink

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type turns struct {
	mu    sync.Mutex
	order []string
}

func (o *turns) add(name string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.order = append(o.order, name)
}

func TestTheCallsOfProgramsGoBeforeTheBackgroundInTheirOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New(Options{Limits: Limits{PerSecond: 1}})
		if _, err := l.Turn(context.Background(), 5, false); err != nil {
			t.Fatal(err)
		}
		var got turns
		var wg sync.WaitGroup
		for _, c := range []struct {
			name       string
			background bool
		}{{"bg1", true}, {"bg2", true}, {"read1", false}, {"read2", false}} {
			ctx := context.Background()
			if c.background {
				ctx = InBackground(ctx)
			}
			wg.Go(func() {
				if _, err := l.Turn(ctx, 5, false); err != nil {
					t.Error(err)
				}
				got.add(c.name)
			})
			synctest.Wait()
		}
		wg.Wait()
		if want := []string{"read1", "read2", "bg1", "bg2"}; !slices.Equal(got.order, want) {
			t.Fatalf("the calls went in the order %v, want %v", got.order, want)
		}
	})
}

func TestABackgroundCallIsNotStarvedByThePrograms(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const aged = 5 * time.Second
		l := New(Options{Limits: Limits{PerSecond: 1, RetryFor: aged}})
		start := time.Now()

		if _, err := l.Turn(context.Background(), 5, false); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var went time.Duration
		wg.Go(func() {
			if _, err := l.Turn(InBackground(context.Background()), 5, false); err != nil {
				t.Error(err)
			}
			went = time.Since(start)
		})
		synctest.Wait()
		for range 3 {
			wg.Go(func() {
				for time.Since(start) < 30*time.Second {
					if _, err := l.Turn(context.Background(), 5, false); err != nil {
						t.Error(err)
					}
				}
			})
		}
		wg.Wait()
		if went < time.Second {
			t.Fatalf("scenario not built: the background call went after %v, before the programs' calls", went)
		}
		if went > aged+2*time.Second {
			t.Fatalf("the background call went after %v under a stream of the programs' calls, want by %v",
				went, aged+2*time.Second)
		}
	})
}

func TestACallWhoseWaitEndsLeavesTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New(Options{Limits: Limits{Units: 1000, UnitsWindow: time.Minute, PerSecond: 1e6}})
		if _, err := l.Turn(context.Background(), 100, false); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		start := time.Now()
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := l.Turn(ctx, 1000, false); err == nil {
				t.Error("a call whose wait ended got its turn")
			}
		})
		synctest.Wait()
		if _, err := l.Turn(context.Background(), 5, false); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took != 500*time.Millisecond {
			t.Fatalf("the call behind one whose wait ended went after %v, want as it ended", took)
		}
		wg.Wait()
	})
}
