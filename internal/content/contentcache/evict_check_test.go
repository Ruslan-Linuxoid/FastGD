package contentcache

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type evictGatedRecords struct {
	*memRecords

	deleting, deleteGo chan struct{}
	armed              chan struct{}
	reading, readGo    chan struct{}
}

func (g *evictGatedRecords) DeletePiece(ino stored.Ino, off int64) error {
	g.deleting <- struct{}{}
	<-g.deleteGo
	return g.memRecords.DeletePiece(ino, off)
}

func (g *evictGatedRecords) ByID(id string) (stored.Item, error) {
	select {
	case <-g.armed:
		g.reading <- struct{}{}
		<-g.readGo
	default:
	}
	return g.memRecords.ByID(id)
}

func TestACheckStartedUnderAnEvictionFindsItsFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		content := bytes.Repeat([]byte("x"), 4096)
		sum := md5.Sum(content)
		md := hex.EncodeToString(sum[:])
		it := stored.Item{Ino: 2, ID: "1clean", Kind: drivekinds.KindFile, RExists: true, Size: 4096, MD5: md}
		rec := &evictGatedRecords{memRecords: newMemRecords(it), deleting: make(chan struct{}), deleteGo: make(chan struct{}),
			armed: make(chan struct{}), reading: make(chan struct{}, 1), readGo: make(chan struct{})}
		if err := rec.AddPiece(2, 0, 4096); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(t.TempDir(), "content")
		p := PathIn(dir, it.ID)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, content, 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := New(Options{Queue: actionqueue.New(), Dir: dir, Records: rec, Size: 1 << 30,
			Log: slog.New(slog.DiscardHandler), Clock: clock.Real{}})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()

		evicted := make(chan error, 1)
		go func() {
			_, err := c.ev.evictPiece(stored.CachedPiece{Ino: 2, ID: it.ID, Off: 0, Len: 4096}, 0)
			evicted <- err
		}()
		<-rec.deleting
		close(rec.armed)
		checked := make(chan error, 1)
		go func() {
			checked <- c.Check(context.Background(), File{Ino: 2, ID: it.ID, Size: 4096, Base: 4096, MD5: md})
		}()
		endEviction := func() {
			close(rec.deleteGo)
			if eerr := <-evicted; eerr != nil {
				t.Fatal(eerr)
			}
		}
		var cerr error
		select {
		case <-rec.reading:
			endEviction()
			close(rec.readGo)
			cerr = <-checked
		case cerr = <-checked:
			endEviction()
		case <-time.After(time.Second):
			close(rec.readGo)
			endEviction()
			cerr = <-checked
		}
		if cerr != nil {
			t.Fatalf("a check started under an eviction failed: %v", cerr)
		}
	})
}
