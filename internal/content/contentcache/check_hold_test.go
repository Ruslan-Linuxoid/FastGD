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
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type readGated struct {
	*memRecords

	armed, reading, readGo chan struct{}
}

func (g *readGated) ByID(id string) (stored.Item, error) {
	select {
	case <-g.armed:
		g.reading <- struct{}{}
		<-g.readGo
	default:
	}
	return g.memRecords.ByID(id)
}

func TestAnEvictionDuringACheckTakesNothing(t *testing.T) {
	content := bytes.Repeat([]byte("x"), 4096)
	sum := md5.Sum(content)
	md := hex.EncodeToString(sum[:])
	it := stored.Item{Ino: 2, ID: "1clean", Kind: drivekinds.KindFile, RExists: true, Size: 4096, MD5: md}
	rec := &readGated{memRecords: newMemRecords(it), armed: make(chan struct{}), reading: make(chan struct{}, 1),
		readGo: make(chan struct{})}
	if err := rec.AddPiece(2, 0, 4096); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "content")
	p := PathIn(dir, it.ID)
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, content, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := New(Options{Queue: actionqueue.New(), Dir: dir, Records: rec, Size: 1 << 30,
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0))})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	close(rec.armed)
	checked := make(chan error, 1)
	go func() {
		checked <- c.Check(context.Background(), File{Ino: 2, ID: it.ID, Size: 4096, Base: 4096, MD5: md})
	}()
	<-rec.reading
	n, err := c.ev.evictPiece(stored.CachedPiece{Ino: 2, ID: it.ID, Off: 0, Len: 4096}, 0)
	close(rec.readGo)
	if err := <-checked; err != nil {
		t.Fatalf("the check: %v", err)
	}
	if err != nil || n != 0 {
		t.Fatalf("an eviction during a check took %d bytes, %v", n, err)
	}
}
