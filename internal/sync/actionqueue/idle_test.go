package actionqueue

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestIdleWaitsForTheActionsNotForTheLeases(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		open := q.Lease(Read, File(9))
		defer open.Release()
		idleSoon(t, q)
		fetch := mustGo(t, q, false, Download, pieceOf(7, 1))
		evict := later(t, q, false, Evict, File(7))
		idle := make(chan error, 1)
		go func() { idle <- q.Idle(t.Context()) }()
		fetch.Done()
		e := got(t, evict)
		select {
		case err := <-idle:
			t.Fatalf("Idle ended while an action runs: %v", err)
		case <-time.After(waitsFor):
		}
		e.Done()
		if err := soon(t, idle); err != nil {
			t.Fatal(err)
		}
	})
}

func TestALiftLastsWhileTheOuterActionWaits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		evict := mustGo(t, q, false, Evict, pieceOf(7, 1))
		ctx, cancel := context.WithCancel(t.Context())
		failed := make(chan error, 1)
		go func() {
			_, err := q.Acquire(ctx, true, Read, pieceOf(7, 1))
			failed <- err
		}()
		waitWaiting(t, q, Read)
		if !liftedNow(q, evict) {
			t.Fatal("the eviction an outer read waits for is not lifted")
		}
		cancel()
		if err := soon(t, failed); !errors.Is(err, context.Canceled) {
			t.Fatalf("the cancelled read: %v", err)
		}
		if liftedNow(q, evict) {
			t.Fatal("the eviction goes as outer after the outer read stopped waiting")
		}
		evict.Done()
	})
}

func liftedNow(q *Queue, t *Ticket) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return t.lifted
}

func TestAnIdleThatEndsLeavesNoWaiterBehind(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		fetch := mustGo(t, q, false, Download, pieceOf(7, 1))
		defer fetch.Done()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := q.Idle(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Idle with its ctx ended: %v", err)
		}
		q.mu.Lock()
		defer q.mu.Unlock()
		if len(q.idle) != 0 {
			t.Fatalf("an Idle that ended left %d waiters", len(q.idle))
		}
	})
}
