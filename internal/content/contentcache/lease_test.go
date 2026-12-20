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

func cachedWhole(t *testing.T, content []byte) (*Cache, File) {
	t.Helper()
	sum := md5.Sum(content)
	md := hex.EncodeToString(sum[:])
	size := int64(len(content))
	it := stored.Item{Ino: 2, ID: "1clean", Kind: drivekinds.KindFile, RExists: true, Size: size, MD5: md}
	rec := newMemRecords(it)
	if err := rec.AddPiece(2, 0, size); err != nil {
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
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, File{Ino: 2, ID: it.ID, Size: size, Base: size, MD5: md}
}

func TestAnOpenFileIsNotEvicted(t *testing.T) {
	c, f := cachedWhole(t, bytes.Repeat([]byte("x"), 4096))
	piece := stored.CachedPiece{Ino: f.Ino, ID: f.ID, Off: 0, Len: f.Size}
	r, err := c.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.ev.evictPiece(piece, 0); err != nil || n != 0 {
		t.Fatalf("eviction took %d bytes of an open file, %v", n, err)
	}
	r.Close()
	if n, err := c.ev.evictPiece(piece, 0); err != nil || n == 0 {
		t.Fatalf("eviction took %d bytes of the closed file, %v", n, err)
	}
}

func TestADropOfAnOpenFileLetsItsReaderReadTheOldVersion(t *testing.T) {
	content := bytes.Repeat([]byte("y"), 4096)
	c, f := cachedWhole(t, content)
	r, err := c.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := c.Invalidate(f.Ino, f.ID); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(content))
	if n, err := r.ReadAt(context.Background(), f, got, 0); err != nil || !bytes.Equal(got[:n], content) {
		t.Fatalf("the reader of the dropped version read %d bytes, %v", n, err)
	}
}

func TestEvictionWaitsOutADropAndAFirstWrite(t *testing.T) {
	c, f := cachedWhole(t, bytes.Repeat([]byte("z"), 4096))
	piece := stored.CachedPiece{Ino: f.Ino, ID: f.ID, Off: 0, Len: f.Size}
	for _, k := range []actionqueue.Kind{actionqueue.Invalidate, actionqueue.FirstWrite} {
		held := c.act(false, k, f.Ino)
		n, err := c.ev.evictPiece(piece, 0)
		held.Done()
		if err != nil || n != 0 {
			t.Fatalf("eviction took %d bytes beside %v, %v", n, k, err)
		}
	}
	if n, err := c.ev.evictPiece(piece, 0); err != nil || n == 0 {
		t.Fatalf("eviction took %d bytes of the free file, %v", n, err)
	}
}
