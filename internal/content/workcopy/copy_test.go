//go:build testhooks

package workcopy

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestDropBaseDuringATruncationLeavesNoBase(t *testing.T) {
	store, c := newCopyOverAStore(t)
	const id, size = "file-1", 3 << 20
	if err := store.PutItems([]stored.Item{{ID: id, Kind: drivekinds.KindFile, Name: "f", Parent: "root",
		Size: size}}); err != nil {
		t.Fatal(err)
	}
	it, err := store.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	tail, fw, err := c.MakeLocal(it.Ino, id, size, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = setBase(store, it.Ino, size, tail)
	fw.Done()
	if err != nil {
		t.Fatal(err)
	}

	truncateWithDropBaseOnItsSync(t, c, it.Ino, id)
	now, err := store.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if now.Base != 0 || now.BaseTail {
		t.Fatalf("the database holds a base of %d bytes, tail missing %v, after the whole file went up", now.Base,
			now.BaseTail)
	}
	if lacks, err := c.LacksBase(t.Context(), Local{Ino: it.Ino, ID: id}); err != nil || lacks {
		t.Fatalf("the working copy still wants bytes of the old version: %v", err)
	}
}

func newCopyOverAStore(t *testing.T) (*database.Store, *Copies) {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	clean, err := contentcache.New(contentcache.Options{Queue: actionqueue.New(), Dir: t.TempDir(),
		Records: store.Content(),
		Size:    1 << 30,
		Log:     slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { clean.Close() })
	return store, New(clean, localcontent.New(clean.Slots()), store, nil, nil)
}

func truncateWithDropBaseOnItsSync(t *testing.T, c *Copies, ino stored.Ino, id string) {
	t.Helper()

	atSync, goOn := make(chan struct{}), make(chan struct{})
	c.syncFile = syncWith(func(fd *os.File) error {
		close(atSync)
		<-goOn
		return fd.Sync()
	})
	dropping := make(chan struct{})
	c.onDropping(func() { close(dropping) })
	done := make(chan error, 2)
	go func() { done <- c.TruncateLocal(t.Context(), Local{Ino: ino, ID: id}, 1000) }()
	<-atSync
	go func() { done <- c.DropBase(ino) }()

	<-dropping
	close(goOn)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestACutWhoseSyncFailsLowersTheBase(t *testing.T) {
	store, c := newCopyOverAStore(t)
	const id, size = "file-1", 3 << 20
	if err := store.PutItems([]stored.Item{{ID: id, Kind: drivekinds.KindFile, Name: "f", Parent: "root",
		Size: size}}); err != nil {
		t.Fatal(err)
	}
	it, err := store.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	_, fw, err := c.MakeLocal(it.Ino, id, size, nil)
	if err != nil {
		t.Fatal(err)
	}
	fw.Done()
	c.syncFile = syncWith(func(*os.File) error { return errors.New("the disk failed") })
	if err := c.TruncateLocal(t.Context(), Local{Ino: it.Ino, ID: id}, 1000); err == nil {
		t.Fatal("a cut whose sync failed went")
	}
	if w := c.working(it.Ino); w.base != 1000 {
		t.Fatalf("after the cut the base is %d bytes", w.base)
	}
}

type syncWith func(*os.File) error

func (s syncWith) Sync(f *os.File) error { return s(f) }
