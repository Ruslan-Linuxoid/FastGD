package contentcache

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestANameMadeHereOutlivesReclaimAndEviction(t *testing.T) {
	c, err := New(Options{Queue: actionqueue.New(), Dir: filepath.Join(t.TempDir(), "content"),
		Records: newMemRecords(stored.Item{ID: "1abc", Ino: 1, Dirty: true}), Size: 1 << 30,
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0))})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	local := localcontent.New(c.Slots())
	if err := local.CreateLocal("1abc"); err != nil {
		t.Fatal(err)
	}
	stop, swept := make(chan struct{}), make(chan error, 1)
	go func() { swept <- sweep(c, stop) }()
	names := make([]string, 0, 200)
	for i := range cap(names) {
		id := fmt.Sprintf("2n%03d", i)
		if err := local.LinkLocal(1, "1abc", id); err != nil {
			t.Fatal(err)
		}
		names = append(names, id)
	}
	close(stop)
	if err := <-swept; err != nil {
		t.Fatal(err)
	}
	if err := sweepOnce(c); err != nil {
		t.Fatal(err)
	}
	for _, id := range names {
		if _, err := os.Stat(c.path(id)); err != nil {
			t.Fatalf("the name %s made here is gone after reclaim and an eviction: %v", id, err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.ev.strays) != 0 {
		t.Fatalf("%d names made here are counted as content no item has", len(c.ev.strays))
	}
}

func sweep(c *Cache, stop <-chan struct{}) error {
	for {
		select {
		case <-stop:
			return nil
		default:
		}
		if err := sweepOnce(c); err != nil {
			return err
		}
	}
}

func sweepOnce(c *Cache) error {
	if err := c.ev.reclaim(); err != nil {
		return err
	}
	_, err := c.ev.evictStrays(1 << 62)
	return err
}

func TestADownloadKeepsOutOfANameWhoseRemovalFailed(t *testing.T) {
	c, err := New(Options{Queue: actionqueue.New(), Dir: filepath.Join(t.TempDir(), "content"),
		Records: newMemRecords(stored.Item{ID: "1abc", Ino: 1, Dirty: true}), Size: 1 << 30,
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0))})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := os.MkdirAll(filepath.Join(c.path("2had"), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := localcontent.New(c.Slots()).UnlinkLocal(1, "2had"); err == nil {
		t.Fatal("the removal of a name that is a folder went")
	}
	if _, err := c.dl.openPiece(nil, File{Ino: 2, ID: "2had"}); !errors.Is(err, errBarred) {
		t.Fatalf("a download into the name a removal left opens with %v", err)
	}
}
