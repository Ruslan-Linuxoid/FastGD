package filesystem

import (
	"sync"
	"testing"
	"time"
)

func TestBackgroundWorkStartsOnlyBeforeAStop(t *testing.T) {
	t.Parallel()
	var g gate
	ran := false
	g.open(func(bg *sync.WaitGroup) { bg.Go(func() { ran = true }) })
	g.bg.Wait()
	if !ran {
		t.Fatal("work did not start before the stop")
	}
	g.starting.Lock()
	start := time.Now()
	if g.drain(50 * time.Millisecond) {
		t.Fatal("the stop told that all ended while a start holds the gate")
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Fatalf("the stop with a grace of 50ms waited %v", waited)
	}
	g.starting.Unlock()
	if g.open(func(*sync.WaitGroup) { t.Error("work started once the stop began") }) {
		t.Error("the gate told that work started once the stop began")
	}
}
