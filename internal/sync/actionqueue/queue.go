package actionqueue

import (
	"context"
	"errors"
	"slices"
	"sync"
)

var ErrStopped = errors.New("stopped")

type Queue struct {
	mu sync.Mutex

	files  map[uint64]*slot
	others []*Ticket

	waiting []*Ticket
	seq     uint64
	used    [resources]int

	busy    int
	stopped bool
	idle    []chan struct{}

	lifted []*Ticket
	slots  sync.Pool
	reads  sync.Pool
}

type slot struct {
	ts []*Ticket
}

func New() *Queue {
	q := &Queue{files: map[uint64]*slot{}}
	q.slots.New = func() any { return new(slot) }
	q.reads.New = func() any { return new(Ticket) }
	return q
}

func (q *Queue) Acquire(ctx context.Context, outer bool, k Kind, objs ...Object) (*Ticket, error) {
	q.mu.Lock()
	t := q.ticket(k, outer, objs)
	if err := q.take(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (q *Queue) Under(ctx context.Context, t *Ticket, outer bool, k Kind, objs ...Object) (*Ticket, error) {
	if t != nil {
		return t.Child(ctx, k, objs...)
	}
	return q.Acquire(ctx, outer, k, objs...)
}

func (q *Queue) Reading(ctx context.Context, o Object, fn func() error) error {
	t, err := q.Acquire(ctx, true, Read, o)
	if err != nil {
		return err
	}
	defer t.Done()
	return fn()
}

func (q *Queue) Lease(k Kind, o Object) Lease {
	lk := leaseOpen
	switch k {
	case Read:
	case Upload:
		lk = leaseSending
	default:
		panic("actionqueue: a lease is of Read or of Upload")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return Lease{}
	}
	t := q.ticket(lk, false, []Object{o})
	q.run(t)
	return Lease{t: t}
}

func (q *Queue) Victim(k Kind, objs []Object) (*Ticket, Object, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return nil, Object{}, false
	}
	for _, o := range objs {
		t := q.ticket(k, false, []Object{o})
		if q.fits(t) && !q.waitedFor(t) {
			q.run(t)
			return t, o, true
		}
	}
	return nil, Object{}, false
}

func (q *Queue) Idle(ctx context.Context) error {
	q.mu.Lock()
	if q.isIdle() {
		q.mu.Unlock()
		return nil
	}
	ch := make(chan struct{})
	q.idle = append(q.idle, ch)
	q.mu.Unlock()
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		q.mu.Lock()
		q.idle = slices.DeleteFunc(q.idle, func(c chan struct{}) bool { return c == ch })
		q.mu.Unlock()
		return ctx.Err()
	}
}

func (q *Queue) Waiting() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.waiting)
}

func (q *Queue) Stop(ctx context.Context) error {
	q.mu.Lock()
	q.stopped = true
	for _, t := range q.waiting {
		t.err = ErrStopped
		q.ungrant(t)
	}
	clear(q.waiting)
	q.waiting = q.waiting[:0]
	q.mu.Unlock()
	return q.Idle(ctx)
}

func (q *Queue) ticket(k Kind, outer bool, objs []Object) *Ticket {
	var t *Ticket
	if k == Read {
		t, _ = q.reads.Get().(*Ticket)
		t.pooled = true
	} else {
		t = new(Ticket)
	}
	t.q, t.kind, t.outer, t.state = q, k, outer, waiting
	if len(objs) <= inline {
		t.objs = append(t.arr[:0], objs...)
	} else {
		t.objs = append([]Object(nil), objs...)
	}
	return t
}

func (q *Queue) recycle(t *Ticket) {
	*t = Ticket{}
	q.reads.Put(t)
}

func (q *Queue) take(ctx context.Context, t *Ticket) error {
	if q.stopped {
		q.mu.Unlock()
		q.drop(t)
		return ErrStopped
	}
	if q.fits(t) && (t.parent != nil || !q.waitedFor(t)) {
		q.run(t)
		q.mu.Unlock()
		return nil
	}
	err := q.wait(ctx, t)
	if err != nil {
		q.drop(t)
	}
	return err
}

func (q *Queue) drop(t *Ticket) {
	if t.pooled {
		q.recycle(t)
	}
}

func (q *Queue) wait(ctx context.Context, t *Ticket) error {
	if q.stopped {
		t.ready = make(chan struct{})
		t.err = ErrStopped
		q.ungrant(t)
		q.mu.Unlock()
		return ErrStopped
	}
	q.seq++
	t.seq = q.seq
	t.ready = make(chan struct{})
	q.waiting = append(q.waiting, t)
	q.pump()
	q.mu.Unlock()
	select {
	case <-t.ready:
	case <-ctx.Done():
		q.mu.Lock()
		if q.unwait(t) {
			t.err = ctx.Err()
			q.ungrant(t)
			q.pump()
		}
		q.mu.Unlock()
		<-t.ready
	}
	q.mu.Lock()
	err := t.err
	t.err = nil
	q.mu.Unlock()
	return err
}

func (q *Queue) ungrant(t *Ticket) {
	t.state = done
	close(t.ready)
}

func (q *Queue) unwait(t *Ticket) bool {
	for i, w := range q.waiting {
		if w == t {
			q.waiting = append(q.waiting[:i], q.waiting[i+1:]...)
			return true
		}
	}
	return false
}

func (q *Queue) isIdle() bool { return q.busy == 0 && len(q.waiting) == 0 }
