package contentcache

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestLinkLocalWaitsForADownloadOfTheFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		waitsForADownload(t, func(c *Cache) error { return localcontent.New(c.Slots()).LinkLocal(7, "1abc", "2def") },
			func(c *Cache) bool { _, err := os.Stat(c.path("2def")); return err == nil })
	})
}

func TestUnlinkLocalWaitsForADownloadOfTheFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		waitsForADownload(t, func(c *Cache) error { return localcontent.New(c.Slots()).UnlinkLocal(7, "1abc") },
			func(c *Cache) bool { _, err := os.Stat(c.path("1abc")); return err != nil })
	})
}

func waitsForADownload(t *testing.T, act func(c *Cache) error, done func(c *Cache) bool) {
	t.Helper()
	c, err := New(Options{Queue: actionqueue.New(),
		Dir: filepath.Join(t.TempDir(), "content"), Records: newMemRecords(), Size: 1 << 30,
		Log: slog.New(slog.DiscardHandler), Clock: clock.Real{},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := localcontent.New(c.Slots()).CreateLocal("1abc"); err != nil {
		t.Fatal(err)
	}
	held := c.act(false, actionqueue.Download, 7)
	acted := make(chan error, 1)
	go func() { acted <- act(c) }()
	for deadline := time.Now().Add(10 * time.Second); c.q.Waiting() == 0; runtime.Gosched() {
		select {
		case err := <-acted:
			held.Done()
			t.Fatalf("the change of names went beside the download: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			held.Done()
			t.Fatal("the change of names never stood in the queue")
		}
	}
	if done(c) {
		t.Fatal("the names changed while the download runs")
	}
	held.Done()
	if err := <-acted; err != nil {
		t.Fatal(err)
	}
	if !done(c) {
		t.Fatal("after the download the names are as they were")
	}
}
