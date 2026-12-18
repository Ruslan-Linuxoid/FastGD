//go:build !race

package actionqueue

import (
	"context"
	"runtime"
	"testing"
)

func TestAReadOfAFreeFileAllocatesNothing(t *testing.T) {
	q := New()
	ctx := context.Background()
	readOnce(ctx, q)
	if n := testing.AllocsPerRun(1000, func() { readOnce(ctx, q) }); n != 0 {
		t.Fatalf("a read allocates %v times", n)
	}
}

func BenchmarkReadOfAFreeFile(b *testing.B) {
	q := New()
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		readOnce(ctx, q)
	}
}

func readOnce(ctx context.Context, q *Queue) {
	t, err := q.Acquire(ctx, true, Read, File(7))
	if err != nil {
		panic(err)
	}
	t.Done()
}

func BenchmarkReadBesideAHundredWaiting(b *testing.B) {
	q := New()
	ctx := context.Background()
	write, err := q.Acquire(ctx, true, FirstWrite, File(1))
	if err != nil {
		b.Fatal(err)
	}
	waiting := make(chan struct{}, 100)
	for range 100 {
		go func() {
			if t, err := q.Acquire(ctx, true, Read, File(1)); err == nil {
				t.Done()
			}
			waiting <- struct{}{}
		}()
	}
	for {
		q.mu.Lock()
		n := len(q.waiting)
		q.mu.Unlock()
		if n == 100 {
			break
		}
		runtime.Gosched()
	}
	b.ReportAllocs()
	for b.Loop() {
		readOnce(ctx, q)
	}
	write.Done()
	for range 100 {
		<-waiting
	}
}
