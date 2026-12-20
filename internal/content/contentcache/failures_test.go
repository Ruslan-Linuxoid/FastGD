package contentcache

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type refusing struct {
	*memRecords

	deleteErr, byIDErr error
}

func (r *refusing) DeletePieces(ino stored.Ino) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	return r.memRecords.DeletePieces(ino)
}

func (r *refusing) ByID(id string) (stored.Item, error) {
	if r.byIDErr != nil {
		return stored.Item{}, r.byIDErr
	}
	return r.memRecords.ByID(id)
}

func cachedFile(t *testing.T, cached bool) (*Cache, *refusing, *logLines, File) {
	t.Helper()
	content := bytes.Repeat([]byte("x"), 4096)
	sum := md5.Sum(content)
	md := hex.EncodeToString(sum[:])
	it := stored.Item{Ino: 2, ID: "1clean", Kind: drivekinds.KindFile, RExists: true, Size: 4096, MD5: md}
	rec := &refusing{memRecords: newMemRecords(it)}
	dir := filepath.Join(t.TempDir(), "content")
	if cached {
		if err := rec.AddPiece(2, 0, 4096); err != nil {
			t.Fatal(err)
		}
		p := PathIn(dir, it.ID)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log := &logLines{}
	source := func(_ context.Context, _, _ string, off, n int64, sink func([]byte) error) error {
		return sink(content[off : off+n])
	}
	c, err := New(Options{Queue: actionqueue.New(), Dir: dir, Records: rec, Size: 1 << 30, Source: downloadFunc(source),
		Log: slog.New(slog.NewTextHandler(log, nil)), Clock: clock.NewFake(time.Unix(0, 0)), Disk: freeDisk(1 << 40)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, rec, log, File{Ino: 2, ID: it.ID, Size: 4096, Base: 4096, MD5: md}
}

func TestARefusedInvalidationLeavesTheOldVersionWhole(t *testing.T) {
	t.Parallel()
	c, rec, _, f := cachedFile(t, true)
	if _, err := c.dl.current(f.Ino); err != nil {
		t.Fatal(err)
	}
	rec.deleteErr = errors.New("the disk is full")
	if err := c.Invalidate(f.Ino, f.ID); err == nil {
		t.Fatal("an invalidation the store refused passed")
	}
	g, _ := c.dl.current(f.Ino)
	if ps, _ := rec.Pieces(f.Ino); len(ps) != 1 || g.stale || !g.pieces.Covers(sparse.Span{Off: 0, End: f.Size}) {
		t.Fatalf("after the refusal the records hold %v, the gen stale %v, pieces %v", ps, g.stale, g.pieces)
	}
	rec.deleteErr = nil
	if err := c.Invalidate(f.Ino, f.ID); err != nil {
		t.Fatal(err)
	}
	if ps, _ := rec.Pieces(f.Ino); len(ps) != 0 || !g.stale {
		t.Fatalf("after the invalidation the records hold %v, the old gen stale %v", ps, g.stale)
	}
}

func TestACheckOfAFileGoneDropsItsRecords(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, rec, _, f := cachedFile(t, true)
		if err := os.Remove(c.path(f.ID)); err != nil {
			t.Fatal(err)
		}
		if err := c.Check(context.Background(), f); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("the check of a file gone: %v", err)
		}
		synctest.Wait()
		if ps, _ := rec.Pieces(f.Ino); len(ps) != 0 {
			t.Fatalf("the records of a file gone stay: %v", ps)
		}
		if err := c.Check(context.Background(), f); err != nil {
			t.Fatalf("the check after the records went: %v", err)
		}
	})
}

func TestACheckWhoseItemCannotBeReadIsStaleAndLogged(t *testing.T) {
	t.Parallel()
	c, rec, log, f := cachedFile(t, true)
	rec.byIDErr = errors.New("the database is locked")
	if err := c.Check(context.Background(), f); !errors.Is(err, ErrStale) {
		t.Fatalf("the check: %v", err)
	}
	if len(log.with("the database is locked")) == 0 {
		t.Fatal("the failure of the store is not logged")
	}
}

func TestACheckThatLostItsGenIsStale(t *testing.T) {
	t.Parallel()
	c, _, _, f := cachedFile(t, true)
	g, err := c.dl.current(f.Ino)
	if err != nil {
		t.Fatal(err)
	}
	c.gens[f.Ino] = c.dl.newGen(nil)
	ch := &check{md5: f.MD5, done: make(chan struct{})}
	if c.ck.runCheck(g, f, ch); !errors.Is(ch.err, ErrStale) {
		t.Fatalf("the check of a gen gone local answers %v", ch.err)
	}
}

func TestAClosedCacheStartsNoCheck(t *testing.T) {
	t.Parallel()
	c, _, _, f := cachedFile(t, true)
	c.Close()
	if err := c.Check(context.Background(), f); !errors.Is(err, errClosed) {
		t.Fatalf("a check after Close: %v", err)
	}
}

func TestAReadDuringAFailedHandOverReadsTheCache(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, _, _, f := cachedFile(t, false)
		r, err := c.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		g, _ := c.dl.current(f.Ino)
		_, handing := c.ev.stopForHandOver(g)
		read := make(chan error, 1)
		go func() {
			_, err := r.ReadAt(context.Background(), f, make([]byte, 100), 0)
			read <- err
		}()
		synctest.Wait()
		c.mu.Lock()
		g.local = false
		c.mu.Unlock()
		close(handing)
		if err := <-read; err != nil {
			t.Fatalf("a read during a hand-over that failed: %v", err)
		}
	})
}

func TestStraysAreCountedPastAFolderThatCannotBeRead(t *testing.T) {
	t.Parallel()
	c, _, log, _ := cachedFile(t, false)
	shut, open := filepath.Join(c.opt.Dir, "00"), filepath.Join(c.opt.Dir, "zz")
	for _, d := range []string{shut, open} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(open, "1stray"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o700) })
	if err := c.ev.countStrays(); err != nil || len(c.ev.strays) != 1 {
		t.Fatalf("strays past a folder that cannot be read: %d, %v", len(c.ev.strays), err)
	}
	if len(log.with("cannot be read")) == 0 {
		t.Fatal("a folder of the cache that cannot be read is not logged")
	}
}
