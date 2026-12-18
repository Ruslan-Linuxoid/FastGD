package contentcache

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	kib = 1 << 10
	mib = 1 << 20
)

type stand struct {
	t     *testing.T
	emu   *driveemulator.Emulator
	drive *driveapi.Client
	rec   *memRecords
	dir   string
	log   *logLines

	tune  func(o *Options)
	cache *Cache
	inos  stored.Ino
}

func onStand(t *testing.T, test func(t *testing.T, s *stand)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		emu := driveemulator.New()
		limits := drivelink.DefaultLimits()
		limits.RetryFor, limits.IdleRead, limits.PerSecond = 300*time.Millisecond, time.Second, 1e6
		cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator", Limits: limits,
			HTTPClient: &http.Client{Transport: inprocess.Transport(emu)}})
		if err != nil {
			t.Fatal(err)
		}
		s := &stand{t: t, emu: emu, drive: cl, rec: newMemRecords(), dir: filepath.Join(t.TempDir(), "content"),
			log: &logLines{}, inos: 1}
		t.Cleanup(func() {
			if s.cache != nil {
				s.cache.Close()
			}
		})
		test(t, s)
	})
}

func (s *stand) options() Options {
	o := Options{Dir: s.dir, Records: s.rec, Queue: actionqueue.New(), Source: downloadFunc(s.download),
		Log: slog.New(slog.NewTextHandler(s.log, nil)), Size: 1 << 30,
		Share: 0.125, TransferTime: 10 * time.Second, Disk: freeDisk(1 << 40),
		Clock: clock.Real{}}
	if s.tune != nil {
		s.tune(&o)
	}
	return o
}

func (s *stand) download(ctx context.Context, id, _ string, off, length int64, sink func([]byte) error) error {
	return s.drive.Stream(ctx, id, off, length, sink)
}

func (s *stand) start() {
	s.t.Helper()
	c, err := New(s.options())
	if err != nil {
		s.t.Fatal(err)
	}
	s.cache = c
}

func (s *stand) restart() {
	s.t.Helper()
	s.cache.Close()
	s.cache = nil
	s.start()
}

func (s *stand) put(name string, content []byte) File {
	id := s.emu.WriteFile(s.emu.Root(), name, content)
	s.inos++
	sum := md5.Sum(content)
	it := stored.Item{Ino: s.inos, ID: id, Name: name, Kind: drivekinds.KindFile, RExists: true,
		Size: int64(len(content)), MD5: hex.EncodeToString(sum[:])}
	s.rec.mu.Lock()
	s.rec.files[id] = it
	s.rec.mu.Unlock()
	return File{Ino: it.Ino, ID: id, Size: it.Size, Base: it.Size, MD5: it.MD5}
}

func (s *stand) open(f File) *Reader {
	s.t.Helper()
	r, err := s.cache.Open(f)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(r.Close)
	return r
}

func (s *stand) readAt(r *Reader, f File, off int64, n int) ([]byte, error) {
	buf := make([]byte, n)
	got, err := r.ReadAt(context.Background(), f, buf, off)
	return buf[:got], err
}

func (s *stand) mustRead(r *Reader, f File, off int64, n int) []byte {
	s.t.Helper()
	got, err := s.readAt(r, f, off, n)
	if err != nil {
		s.t.Fatalf("read %d at %d: %v", n, off, err)
	}
	return got
}

func (s *stand) readClosed(f File) []byte {
	s.t.Helper()
	r, err := s.cache.Open(f)
	if err != nil {
		s.t.Fatal(err)
	}
	defer r.Close()
	got := s.mustRead(r, f, 0, int(f.Size))
	waitUntil(s.t, func() bool { return cachedBytes(s.pieces(f)) == f.Size })
	return got
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the condition did not come within a minute")
		}
	}
}

func randomBytes(n int, seed uint64) []byte {
	var key [32]byte
	binary.LittleEndian.PutUint64(key[:], seed)
	b := make([]byte, n)
	_, _ = rand.NewChaCha8(key).Read(b)
	return b
}

type logLines struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logLines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logLines) with(substr string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for line := range strings.Lines(l.buf.String()) {
		if strings.Contains(line, substr) {
			out = append(out, line)
		}
	}
	return out
}

type freeDisk int64

func (d freeDisk) Free() (int64, error) { return int64(d), nil }

type diskFunc func() (int64, error)

func (f diskFunc) Free() (int64, error) { return f() }

type downloadFunc Source

func (d downloadFunc) Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return d(ctx, id, rev, off, length, sink)
}
