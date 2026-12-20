//go:build testhooks

package contentcache

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type gatedRecords struct {
	*memRecords

	mu      sync.Mutex
	gate    chan struct{}
	entered chan struct{}
}

func (g *gatedRecords) DirtyIDs() ([]string, error) {
	g.mu.Lock()
	gate, entered := g.gate, g.entered
	g.entered = nil
	g.mu.Unlock()
	if gate != nil {
		if entered != nil {
			close(entered)
		}
		<-gate
	}
	return g.memRecords.DirtyIDs()
}

func TestDirtyOverWaitsForTheCountUnderWay(t *testing.T) {
	t.Parallel()
	id := "dirty-file"
	rec := &gatedRecords{memRecords: newMemRecords(stored.Item{Ino: 2, ID: id, Dirty: true})}
	c, err := New(Options{Queue: actionqueue.New(),
		Dir: filepath.Join(t.TempDir(), "content"), Records: rec, Size: 1 << 20,
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0)),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := os.MkdirAll(filepath.Dir(c.path(id)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.path(id), bytes.Repeat([]byte{1}, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	gate, entered := make(chan struct{}), make(chan struct{})
	rec.mu.Lock()
	rec.gate, rec.entered = gate, entered
	rec.mu.Unlock()
	c.Changed()

	go c.ev.refresh(false)
	<-entered
	waits := make(chan struct{})
	c.room.OnRefreshWaits(func() { close(waits) })
	release := func() {
		rec.mu.Lock()
		rec.gate = nil
		rec.mu.Unlock()
		close(gate)
	}
	over := make(chan int64, 1)
	go func() { over <- c.DirtyOver() }()
	select {
	case got := <-over:
		release()
		t.Fatalf("the look at the dirty files past the limit took %d bytes before the count under way", got)
	case <-waits:
	}
	release()
	if got := <-over; got <= 0 {
		t.Fatalf("2 MiB of dirty files are %d bytes over a limit of 1 MiB", got)
	}
}
