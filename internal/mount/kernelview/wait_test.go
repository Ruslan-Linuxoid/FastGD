package kernelview

import (
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func TestAWaitGoesBesideNamesTold(t *testing.T) {
	t.Parallel()
	v := New(nil, slog.New(slog.DiscardHandler))
	v.Listen()
	go func() {
		for {
			told, ok := v.Next()
			if !ok {
				return
			}
			told.Done()
		}
	}()
	var wg sync.WaitGroup
	var told atomic.Bool
	for range 4 {
		wg.Go(func() {
			for range 2000 {
				v.Named(1, "a")
				runtime.Gosched()
			}
		})
	}
	go func() { wg.Wait(); told.Store(true) }()
	for !told.Load() {
		v.Wait()
	}
	wg.Wait()
	v.Wait()
	v.Stop()
}

func TestNotesToldDoneTwiceAreDoneOnce(t *testing.T) {
	t.Parallel()
	v := New(nil, slog.New(slog.DiscardHandler))
	v.Listen()
	v.Named(1, "a")
	told, ok := v.Next()
	if !ok {
		t.Fatal("no notes for a name told")
	}
	told.Done()
	told.Done()
	v.Wait()
	v.Stop()
}

func TestAHoldSetWhileNotesGoIsNoRace(t *testing.T) {
	t.Parallel()
	v := New(nil, slog.New(slog.DiscardHandler))
	v.Listen()
	go func() {
		for {
			told, ok := v.Next()
			if !ok {
				return
			}
			told.Done()
		}
	}()
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 200 {
			v.Named(1, "a")
		}
	})
	for range 200 {
		v.Hold(func(string) error { return nil })
		v.Hold(nil)
	}
	wg.Wait()
	v.Wait()
	v.Stop()
}
