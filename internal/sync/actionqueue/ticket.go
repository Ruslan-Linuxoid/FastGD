package actionqueue

import "context"

type state uint8

const (
	waiting state = iota + 1
	running
	done
)

const inline = 4

type Ticket struct {
	q     *Queue
	kind  Kind
	outer bool

	lifted bool
	objs   []Object
	arr    [inline]Object
	seq    uint64
	state  state
	parent *Ticket
	ready  chan struct{}
	err    error

	pooled bool
}

func kin(t, a *Ticket) bool {
	for p := t; p != nil; p = p.parent {
		if p == a {
			return true
		}
	}
	for p := a.parent; p != nil; p = p.parent {
		if p == t {
			return true
		}
	}
	return false
}

func (t *Ticket) Done() {
	if t == nil {
		return
	}
	q := t.q
	q.mu.Lock()
	if t.state == running {
		q.unrun(t)
	}
	t.state = done
	q.pump()
	q.mu.Unlock()
	if t.pooled {
		q.recycle(t)
	}
}

func (t *Ticket) Yield(ctx context.Context) error {
	q := t.q
	q.mu.Lock()
	if t.state != running {
		q.mu.Unlock()
		return nil
	}
	q.unrun(t)
	t.state = waiting
	return q.wait(ctx, t)
}

func (t *Ticket) Child(ctx context.Context, k Kind, objs ...Object) (*Ticket, error) {
	q := t.q
	q.mu.Lock()
	if t.state == done || t.pooled {
		q.mu.Unlock()
		panic("actionqueue: a child of an action that is done, or of a read")
	}
	c := q.ticket(k, t.outer || t.lifted, objs)
	c.parent = t
	if err := q.take(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (t *Ticket) rank() int {
	r := int(heavy - weights[t.kind])
	if t.outer || t.lifted {
		r += int(heavy) + 1
	}
	return r
}

type Lease struct {
	t *Ticket
}

func (l Lease) Release() {
	if l.t != nil {
		l.t.Done()
	}
}
