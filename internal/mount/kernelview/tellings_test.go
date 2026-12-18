package kernelview

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestBegunWaitsNotForATellingBegunAfter(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var ts tellings
		first, later := make(chan struct{}), make(chan struct{})
		ts.Go(func() { <-first })
		ended := make(chan bool, 1)
		go func() { ended <- ts.Begun(time.Hour) }()
		synctest.Wait()
		ts.Go(func() { <-later })
		close(first)
		synctest.Wait()
		select {
		case ok := <-ended:
			if !ok {
				t.Fatal("Begun gave up on a telling that ended")
			}
		default:
			t.Fatal("Begun waits for a telling begun after it")
		}
		close(later)
		ts.Wait()
	})
}

func TestBegunGivesUpWithinItsBound(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var ts tellings
		stuck := make(chan struct{})
		ts.Go(func() { <-stuck })
		start := time.Now()
		if ts.Begun(time.Minute) || time.Since(start) != time.Minute {
			t.Fatalf("Begun of a stuck telling returned after %v, want false after a minute", time.Since(start))
		}
		waited := make(chan struct{})
		go func() { ts.Wait(); close(waited) }()
		synctest.Wait()
		select {
		case <-waited:
			t.Fatal("Wait returned while a telling goes")
		default:
		}
		close(stuck)
		<-waited
	})
}
