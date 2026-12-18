package actionqueue

import (
	"context"
	"errors"
	"testing"
	"time"
)

const waitsFor = 50 * time.Millisecond

func mustGo(t *testing.T, q *Queue, outer bool, k Kind, objs ...Object) *Ticket {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tk, err := q.Acquire(ctx, outer, k, objs...)
	if err != nil {
		t.Fatalf("%v on %v does not go: %v", k, objs, err)
	}
	return tk
}

func mustWait(t *testing.T, q *Queue, outer bool, k Kind, objs ...Object) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), waitsFor)
	defer cancel()
	type result struct {
		tk  *Ticket
		err error
	}
	ch := make(chan result, 1)
	go func() {
		tk, err := q.Acquire(ctx, outer, k, objs...)
		ch <- result{tk, err}
	}()
	var r result
	select {
	case r = <-ch:
	case <-time.After(waitsFor + 5*time.Second):
		t.Fatalf("%v on %v does not end with its ctx", k, objs)
	}
	if r.err == nil {
		r.tk.Done()
		t.Fatalf("%v on %v goes, want it to wait", k, objs)
	}
	if !errors.Is(r.err, context.DeadlineExceeded) {
		t.Fatalf("%v on %v: %v, want it to wait", k, objs, r.err)
	}
}

func later(t *testing.T, q *Queue, outer bool, k Kind, objs ...Object) <-chan *Ticket {
	t.Helper()
	ch := make(chan *Ticket, 1)
	done := make(chan struct{})

	t.Cleanup(func() {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("a waiting action did not end with its test")
		}
	})
	go func() {
		defer close(done)
		tk, err := q.Acquire(t.Context(), outer, k, objs...)
		if err != nil && t.Context().Err() == nil {
			t.Error(err)
		}
		ch <- tk
	}()
	waitWaiting(t, q, k)
	return ch
}

func waitWaiting(t *testing.T, q *Queue, k Kind) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		q.mu.Lock()
		for _, w := range q.waiting {
			if w.kind == k {
				q.mu.Unlock()
				return
			}
		}
		q.mu.Unlock()
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("no %v waits", k)
}

func got(t *testing.T, ch <-chan *Ticket) *Ticket {
	t.Helper()
	select {
	case tk := <-ch:
		if tk == nil {
			t.Fatal("the waiting action failed")
		}
		return tk
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting action did not go")
		return nil
	}
}

func still(t *testing.T, ch <-chan *Ticket) {
	t.Helper()
	select {
	case tk := <-ch:
		tk.Done()
		t.Fatal("the waiting action went")
	case <-time.After(waitsFor):
	}
}

func soon(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the action did not end")
		return nil
	}
}

func inTime(t *testing.T, call func() error) error {
	t.Helper()
	ch := make(chan error, 1)
	go func() { ch <- call() }()
	return soon(t, ch)
}

func idleSoon(t *testing.T, q *Queue) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := q.Idle(ctx); err != nil {
		t.Fatalf("the queue is not idle: %v", err)
	}
}

func objectsOf(k Kind) []Object {
	switch k {
	case MountChange, Tick, CopyPass:
		return []Object{Place("/home/u/docs")}
	case ToStream:
		return []Object{Place("/home/u/docs"), Subtree("f1", "root")}
	case SealMark:

		return []Object{Place("/home/u/docs"), Subtree("f1", "root"), ResealList, DriveToken}
	case Reseal:
		return []Object{Subtree("f1", "root"), ResealList}
	case Name:
		return []Object{File(7), Subtree("f1", "root")}
	case Write, FirstWrite, Upload:
		return []Object{File(7), Subtree("f1", "root")}
	case Apply, ReadAnew:
		return []Object{File(7), DriveToken}
	}
	return []Object{File(7)}
}
