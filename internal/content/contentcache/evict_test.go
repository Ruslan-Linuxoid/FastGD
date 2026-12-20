package contentcache

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type noHoles struct{}

func (noHoles) PunchHole(int, int64, int64) error { return syscall.EOPNOTSUPP }

func TestNewRefusesAFileSystemWithoutHoles(t *testing.T) {
	_, err := New(Options{Queue: actionqueue.New(),
		Dir: t.TempDir(), Records: newMemRecords(), Size: 1 << 30,
		puncher: noHoles{},
	})
	if err == nil || !strings.Contains(err.Error(), "cannot cut holes") {
		t.Fatalf("a file system that cannot cut holes got %v", err)
	}
}

func TestNoIDLeadsOutOfTheCache(t *testing.T) {
	root := t.TempDir()
	c, err := New(Options{Queue: actionqueue.New(),
		Dir: filepath.Join(root, "content"), Records: newMemRecords(), Size: 1 << 30,
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0)),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	victim := filepath.Join(root, "victim")
	if err := os.WriteFile(victim, []byte("not the cache's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := localcontent.New(c.Slots()).CreateLocal("1abc"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ab/../../victim", "../victim", "..", ".", "", "a\x00b", `a\b`} {
		if err := localcontent.New(c.Slots()).LinkLocal(1, "1abc", id); err == nil {
			t.Errorf("the content got the name of %q", id)
		}
		_ = localcontent.New(c.Slots()).UnlinkLocal(1, id)
		_ = localcontent.New(c.Slots()).MoveLocal("1abc", id, diskio.Program)
		if got, err := os.ReadFile(victim); err != nil || string(got) != "not the cache's" {
			t.Fatalf("after the id %q the file beside the cache holds %q: %v", id, got, err)
		}
		if _, _, err := localcontent.New(c.Slots()).LocalStat("1abc"); err != nil {
			t.Fatalf("after the id %q the content of the file is gone: %v", id, err)
		}
	}
}
