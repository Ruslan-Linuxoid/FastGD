package drivelink

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

type queue struct {
	pace *pacer

	aged time.Duration

	mu      sync.Mutex
	waiting []*waiter
	timer   clock.Timer
}

type waiter struct {
	units             int
	write, background bool
	came              time.Time

	turn chan *Spend
}

func (q *queue) wait(ctx context.Context, units int, write, background bool) (*Spend, error) {
	w := &waiter{units: units, write: write, background: background, came: q.pace.clock.Now(), turn: make(chan *Spend, 1)}
	q.mu.Lock()
	q.waiting = append(q.waiting, w)
	q.grantLocked()
	q.mu.Unlock()
	select {
	case s := <-w.turn:
		return s, nil
	case <-ctx.Done():
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, x := range q.waiting {
		if x == w {
			q.waiting = append(q.waiting[:i], q.waiting[i+1:]...)

			q.grantLocked()
			return nil, ctx.Err()
		}
	}

	return <-w.turn, nil
}

func (q *queue) grant() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.grantLocked()
}

func (q *queue) grantLocked() {
	for {
		w, wait := q.next(q.pace.clock.Now())
		if w == nil {
			q.wakeIn(wait)
			return
		}
		w.turn <- q.take(w)
	}
}

func (q *queue) next(now time.Time) (*waiter, time.Duration) {
	var wait time.Duration
	soonest := func(d time.Duration) {
		d = max(d, time.Nanosecond)
		if wait == 0 || d < wait {
			wait = d
		}
	}
	full := map[bool]bool{}
	for _, w := range q.ranked(now) {
		if w.background && now.Sub(w.came) < q.aged {
			soonest(w.came.Add(q.aged).Sub(now))
		}
		if full[w.write] {
			continue
		}
		ok, d := q.pace.rate(w.write).room(now)
		if !ok {
			full[w.write] = true
			soonest(d)
			continue
		}
		if ok, d := q.pace.fits(w.units, now); !ok {
			soonest(d)
			return nil, wait
		}
		return w, 0
	}
	return nil, wait
}

func (q *queue) ranked(now time.Time) []*waiter {
	young := func(w *waiter) bool { return w.background && now.Sub(w.came) < q.aged }
	out := slices.Clone(q.waiting)
	slices.SortStableFunc(out, func(a, b *waiter) int {
		switch ya, yb := young(a), young(b); {
		case ya == yb:
			return 0
		case yb:
			return -1
		}
		return 1
	})
	return out
}

func (q *queue) take(w *waiter) *Spend {
	now := q.pace.clock.Now()
	q.pace.rate(w.write).count(now)
	s := q.pace.take(w.units, now)
	for i, x := range q.waiting {
		if x == w {
			q.waiting = append(q.waiting[:i], q.waiting[i+1:]...)
			break
		}
	}
	return s
}

func (q *queue) wakeIn(d time.Duration) {
	if q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
	if len(q.waiting) == 0 || d <= 0 {
		return
	}
	q.timer = q.pace.clock.AfterFunc(d, q.grant)
}
