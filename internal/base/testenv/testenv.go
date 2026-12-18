package testenv

import (
	"context"
	"encoding/binary"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

func Limits() drivelink.Limits {
	d := drivelink.DefaultLimits()
	d.RetryFor, d.IdleRead, d.PerSecond = 300*time.Millisecond, time.Second, 1e6
	return d
}

func Epoch() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

const (
	UID = 1234
	GID = 5678
)

type Env struct {
	T     testing.TB
	Emu   *driveemulator.Emulator
	Srv   *httptest.Server
	Clock *clock.Fake
	Drive *driveapi.Client
	Dir   string
	FS    *filesystem.FS
	Log   *slog.Logger

	CacheSize int64

	TransferTime time.Duration

	Tune func(*filesystem.Options)
	logs *testWriter

	hc *http.Client

	front fronted
}

func New(tb testing.TB, opts ...driveemulator.Option) *Env {
	tb.Helper()
	if OnBubbleTime() {
		return bubbleEnv(tb, opts...)
	}
	clk := clock.NewFake(Epoch())
	emu := driveemulator.New(append([]driveemulator.Option{driveemulator.WithClock(clk)}, opts...)...)
	front := frontOf(emu)
	srv := httptest.NewServer(front)
	conns := new(dialed)
	tb.Cleanup(func() {
		srv.Close()
		conns.end(tb)
	})
	return newEnv(tb, front, clk, srv, srv.URL, conns.client())
}

func newEnv(tb testing.TB, front fronted, clk *clock.Fake, srv *httptest.Server, url string, hc *http.Client) *Env {
	tb.Helper()
	logs := newTestWriter(tb)
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: url, HTTPClient: hc, Limits: Limits()})
	if err != nil {
		tb.Fatal(err)
	}
	return &Env{T: tb, Emu: front.emu, Srv: srv, Clock: clk, Drive: cl, Dir: tb.TempDir(), Log: log, CacheSize: 1 << 30,
		TransferTime: config.DefaultTransferTime, logs: logs, hc: hc, front: front}
}

func (e *Env) Logs(substr string) []string {
	e.logs.mu.Lock()
	defer e.logs.mu.Unlock()
	var out []string
	for _, l := range e.logs.lines {
		if strings.Contains(l, substr) {
			out = append(out, l)
		}
	}
	return out
}

func (e *Env) SetSpeed(s driveapi.Speed) {
	e.T.Helper()
	e.newClient(driveapi.Options{Limits: Limits(), Speed: s})
}

func (e *Env) Start() *filesystem.FS {
	e.T.Helper()
	fs, err := e.Open()
	if err != nil {
		e.T.Fatal(err)
	}
	return fs
}

func (e *Env) Open() (*filesystem.FS, error) {
	opt := filesystem.Options{
		CacheDir: e.Dir,
		Drive:    e.Drive,
		Clock:    e.Clock,
		UID:      UID,
		GID:      GID,

		FileMode: 0o644,
		DirMode:  0o755,
		Log:      e.Log,

		CacheSize:     e.CacheSize,
		TransferTime:  e.TransferTime,
		PrefetchShare: config.DefaultPrefetchShare,
		Queue:         actionqueue.New(),
	}
	if e.Tune != nil {
		e.Tune(&opt)
	}
	store, err := recovery.OpenStore(opt.CacheDir, e.Clock.Now(), e.Log)
	if err != nil {
		return nil, err
	}
	fs, err := filesystem.Open(context.Background(), opt, store)
	if err != nil {
		return nil, err
	}
	e.FS = fs
	e.T.Cleanup(func() { fs.Close() })
	return fs, nil
}

func (e *Env) Restart() *filesystem.FS {
	e.T.Helper()
	if e.FS != nil {
		if err := e.FS.Close(); err != nil {
			e.T.Fatal(err)
		}
	}
	return e.Start()
}

func (e *Env) Resolve(path string) (filesystem.Attr, error) {
	a, err := e.FS.Nodes.GetAttr(uint64(stored.RootIno))
	if err != nil {
		return a, err
	}
	if top, ok := strings.CutPrefix(path, "/"); ok {
		path = top
	} else {
		path = drivekinds.MyDriveName + "/" + path
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" {
			continue
		}
		if a, err = e.FS.Nodes.Lookup(a.Ino, part); err != nil {
			return a, err
		}
	}
	return a, nil
}

func (e *Env) MustResolve(path string) filesystem.Attr {
	e.T.Helper()
	a, err := e.Resolve(path)
	if err != nil {
		e.T.Fatalf("resolve %q: %v", path, err)
	}
	return a
}

func (e *Env) Names(path string) []string {
	e.T.Helper()
	a := e.MustResolve(path)
	entries, err := e.FS.Nodes.ReadDir(a.Ino)
	if err != nil {
		e.T.Fatalf("readdir %q: %v", path, err)
	}
	names := make([]string, len(entries))
	for i, en := range entries {
		names[i] = en.Name
	}
	return names
}

func RequireErrno(tb testing.TB, err error, want syscall.Errno) {
	tb.Helper()
	if err != want {
		tb.Fatalf("got error %v, want %v", err, want)
	}
}

type testWriter struct {
	mu    sync.Mutex
	t     testing.TB
	done  bool
	lines []string
}

func newTestWriter(tb testing.TB) *testWriter {
	tb.Helper()
	w := &testWriter{t: tb}
	tb.Cleanup(func() {
		w.mu.Lock()
		w.done = true
		w.mu.Unlock()
	})
	return w
}

func (w *testWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.done {
		line := strings.TrimRight(string(p), "\n")
		w.t.Log(line)
		w.lines = append(w.lines, line)
	}
	return len(p), nil
}

func RandomBytes(n int, seed uint64) []byte {
	var key [32]byte
	binary.LittleEndian.PutUint64(key[:], seed)
	b := make([]byte, n)

	_, _ = rand.NewChaCha8(key).Read(b)
	return b
}

func (e *Env) Transport() http.RoundTripper { return e.hc.Transport }

func (e *Env) newClient(o driveapi.Options) {
	e.T.Helper()
	o.BaseURL, o.HTTPClient = "http://emulator", &http.Client{Transport: traced{inprocess.Transport(e.Emu)}}
	if e.Srv != nil {
		o.BaseURL, o.HTTPClient = e.Srv.URL, e.hc
	}
	cl, err := driveapi.New(context.Background(), o)
	if err != nil {
		e.T.Fatal(err)
	}
	e.Drive = cl
}
