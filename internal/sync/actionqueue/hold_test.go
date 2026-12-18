package actionqueue

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestASetOfObjectsIsTakenWhole(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		read := mustGo(t, q, true, Read, File(7))
		apply := later(t, q, false, Apply, File(7), File(8), DriveToken)
		q.mu.Lock()
		held := q.files[8] != nil
		q.mu.Unlock()
		if held {
			t.Fatal("the waiting application holds a file of its set")
		}
		mustWait(t, q, false, Record, File(8))
		read.Done()
		a := got(t, apply)
		mustWait(t, q, false, Record, File(8))
		a.Done()
	})
}

func TestAChildWaitsOnlyForTheActionsThatRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		write := mustGo(t, q, true, FirstWrite, File(7))
		childCtx, stop := context.WithTimeout(t.Context(), 5*time.Second)
		defer stop()
		var check *Ticket
		err := inTime(t, func() (err error) { check, err = write.Child(childCtx, Check, File(7)); return err })
		if err != nil {
			t.Fatalf("a child does not go beside its parent: %v", err)
		}
		if !check.outer {
			t.Fatal("a child of an outer action goes as inner")
		}
		check.Done()
		read := later(t, q, true, Read, pieceOf(7, 1))
		var evict *Ticket
		err = inTime(t, func() (err error) { evict, err = write.Child(childCtx, Evict, pieceOf(7, 1)); return err })
		if err != nil {
			t.Fatalf("a child waits for an action that waits: %v", err)
		}
		evict.Done()
		fetch := mustGo(t, q, false, Download, pieceOf(8, 2))
		ctx, cancel := context.WithTimeout(t.Context(), waitsFor)
		defer cancel()
		if err := inTime(t, func() error { _, err := write.Child(ctx, Evict, File(8)); return err }); !errors.Is(err,
			context.DeadlineExceeded) {
			t.Fatalf("a child goes beside an action in its way that runs: %v", err)
		}
		fetch.Done()
		write.Done()
		got(t, read).Done()
	})
}

func TestAChildOfAnActionThatIsDonePanics(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		write := mustGo(t, q, true, FirstWrite, File(7))
		write.Done()
		defer func() {
			if recover() == nil {
				t.Fatal("a child of an action that is done does not panic")
			}
		}()
		_, _ = write.Child(t.Context(), Download, pieceOf(7, 1))
	})
}

func TestLeasesKeepTheirFileFromWhatTheyHold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		open := q.Lease(Read, File(7))
		victim, o, ok := q.Victim(Evict, []Object{File(7), File(8)})
		if !ok || o.ino != 8 {
			t.Fatalf("eviction took %+v, %v; want the free file 8", o, ok)
		}
		victim.Done()
		dropping, _, ok := q.Victim(Invalidate, []Object{File(7)})
		if !ok {
			t.Fatal("the clean content of the open file is not dropped")
		}
		dropping.Done()
		mustGo(t, q, true, Write, File(7)).Done()
		open.Release()
		sending := q.Lease(Upload, File(7))
		mustWait(t, q, false, Upload, File(7))
		mustWait(t, q, false, Conflict, File(7))
		sending.Release()
		idleSoon(t, q)
	})
}

func TestAVictimIsNotAFileAnActionWaitsFor(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		write := mustGo(t, q, true, Apply, File(7))
		read := later(t, q, true, Read, File(7))
		victim, o, ok := q.Victim(Evict, []Object{File(7), File(8)})
		if !ok || o.ino != 8 {
			t.Fatalf("eviction took %+v, %v; want the file 8, which nothing waits for", o, ok)
		}
		victim.Done()
		write.Done()
		got(t, read).Done()
	})
}

func TestResourcesHaveTheirLimits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		const four = 4
		ups := make([]*Ticket, 0, four)
		for i := range four {
			ups = append(ups, mustGo(t, q, false, Upload, File(uint64(i+1))))
		}
		mustWait(t, q, false, Upload, File(99))
		ups[0].Done()
		mustGo(t, q, false, Upload, File(99)).Done()
		pass := mustGo(t, q, false, CopyPass, Place("/home/u/a"))
		mustWait(t, q, true, MountChange, Place("/home/u/b"))
		pass.Done()
		for _, u := range ups[1:] {
			u.Done()
		}
	})
}

func TestAWaitingActionIsCancelledByItsContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		fetch := mustGo(t, q, false, Download, pieceOf(7, 1))
		ctx, cancel := context.WithCancel(t.Context())
		failed := make(chan error, 1)
		go func() {
			_, err := q.Acquire(ctx, false, Evict, File(7), File(8))
			failed <- err
		}()
		waitWaiting(t, q, Evict)
		mustWait(t, q, true, Read, File(8))
		cancel()
		if err := soon(t, failed); !errors.Is(err, context.Canceled) {
			t.Fatalf("the cancelled action: %v", err)
		}
		mustGo(t, q, true, Read, File(8)).Done()
		fetch.Done()
	})
}

func TestStopEndsTheQueue(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		q.Lease(Read, File(9))
		evict := mustGo(t, q, false, Evict, File(7))
		failed := make(chan error, 1)
		go func() {
			_, err := q.Acquire(t.Context(), true, Read, File(7))
			failed <- err
		}()
		waitWaiting(t, q, Read)
		stopped := make(chan error, 1)
		go func() { stopped <- q.Stop(t.Context()) }()
		if err := soon(t, failed); !errors.Is(err, ErrStopped) {
			t.Fatalf("the waiting action at a stop: %v", err)
		}
		if _, err := q.Acquire(t.Context(), true, Read, File(8)); !errors.Is(err, ErrStopped) {
			t.Fatalf("a new action after a stop: %v", err)
		}
		evict.Done()
		if err := soon(t, stopped); err != nil {
			t.Fatal(err)
		}
	})
}
