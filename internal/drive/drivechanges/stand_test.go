package drivechanges_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

type stand struct {
	*drivechanges.Changes

	t     *testing.T
	emu   *driveemulator.Emulator
	drive *driveapi.Client
	dir   string

	fault func(step string) error

	fields string

	clock clock.Clock

	store *database.Store
	cache *contentcache.Cache
	local *localcontent.Content
	edits *localedits.Files
	seals *encryption.Policy
	shown *kernelview.View
	queue *actionqueue.Queue

	limits *quota.Quota

	key *encryption.Key

	through http.RoundTripper
	front   atomic.Pointer[http.Handler]

	lost atomic.Pointer[lostRequests]
}

type fronted struct{ s *stand }

func (f fronted) RoundTrip(r *http.Request) (*http.Response, error) {
	if lost := f.s.lost.Load(); lost != nil && lost.match(r) {
		return lost.over.RoundTrip(r)
	}
	h := f.s.front.Load()
	if h == nil {
		return f.s.through.RoundTrip(r)
	}
	rec := httptest.NewRecorder()
	(*h).ServeHTTP(rec, r)
	return rec.Result(), nil
}

func (s *stand) serve(h http.Handler) { s.front.Store(&h) }

func onStand(t *testing.T, test func(t *testing.T, s *stand), opts ...driveemulator.Option) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		s := &stand{t: t, emu: driveemulator.New(opts...), dir: t.TempDir()}
		s.through = inprocess.Transport(s.emu)
		cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator", Limits: testenv.Limits(),
			HTTPClient: &http.Client{Transport: fronted{s}}})
		if err != nil {
			t.Fatal(err)
		}
		s.drive = cl
		t.Cleanup(s.close)
		test(t, s)
	})
}

type noneOpen struct{}

func (noneOpen) Opened(stored.Ino) bool { return false }

func (s *stand) open() {
	s.t.Helper()
	t := s.t
	store, err := database.Open(filepath.Join(s.dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	var c clock.Clock = clock.Real{}
	if s.clock != nil {
		c = s.clock
	}
	s.store, s.queue = store, actionqueue.New()
	s.shown = kernelview.New(filetree.New(store), log)
	if s.seals, err = encryption.NewPolicy(store, encryption.Access{Key: s.key}, s.queue, s.dir, driveapi.FieldsMark(),
		log); err != nil {
		t.Fatal(err)
	}
	limits := quota.New(store, c, quota.Limits{}, log)
	s.limits = limits
	fields := driveapi.FieldsMark()
	if s.fields != "" {
		fields = s.fields
	}
	var changes *drivechanges.Changes
	if s.cache, err = contentcache.New(contentcache.Options{Dir: filepath.Join(s.dir, "content"), Records: store.Content(),
		Queue: s.queue, Source: downloadFunc(s.download), Log: log, Size: 1 << 30, Clock: c}); err != nil {
		t.Fatal(err)
	}
	s.local = localcontent.New(s.cache.Slots())
	s.edits = localedits.Open(localedits.Options{Disk: s.cache, Local: s.local, Store: store.Local(),
		Marks: store.Local(), Drive: s.drive,
		Source: sources{s.download, s.drive.StreamRevision}, Clock: c, Log: log, Queue: s.queue}, nil)
	resolver := conflicts.New(conflicts.Options{Store: store, Cache: s.cache, Local: s.local, Edits: s.edits,
		Shown:  s.shown,
		Opened: noneOpen{}, Log: log, Clock: c, Drive: s.drive, Seals: s.seals.Kept, Queue: s.queue}, nil)
	changes = drivechanges.New(drivechanges.Options{Store: store, Cache: s.cache, Edits: s.edits, Seals: s.seals,
		Limits: limits, Shown: s.shown, Conflicts: resolver, Trust: recovery.NewTrust(s.dir, log),
		Drive: s.drive, FieldsMark: fields, Clock: c, Log: log, Queue: s.queue}, s.atFault)
	s.Changes = changes
}

func (s *stand) atFault(step string) error {
	if s.fault == nil {
		return nil
	}
	return s.fault(step)
}

func (s *stand) download(ctx context.Context, id, _ string, off, length int64, sink func([]byte) error) error {
	return s.drive.Stream(ctx, id, off, length, sink)
}

func (s *stand) start() {
	s.t.Helper()
	s.open()
	if err := s.InitialLoad(context.Background()); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stand) close() {
	if s.store == nil {
		return
	}
	s.shown.Stop()
	s.cache.Close()
	s.store.Close()
	s.store = nil
}

func (s *stand) restart() {
	s.t.Helper()
	s.close()
	s.open()
}

func (s *stand) poll() {
	s.t.Helper()
	if err := s.PollChanges(context.Background()); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stand) read() []byte {
	s.t.Helper()
	const path = "f.bin"
	f := s.edits.FileOf(s.mustAt(path))
	r, err := s.cache.Open(f)
	if err != nil {
		s.t.Fatal(err)
	}
	defer r.Close()
	b := make([]byte, f.Size)
	if n, err := r.ReadAt(context.Background(), f, b, 0); err != nil || int64(n) != f.Size {
		s.t.Fatalf("read %d of %d bytes of %s: %v", n, f.Size, path, err)
	}
	return b
}

type downloadFunc contentcache.Source

func (d downloadFunc) Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return d(ctx, id, rev, off, length, sink)
}

type sources struct{ version, revision contentcache.Source }

func (s sources) Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return s.version(ctx, id, rev, off, length, sink)
}

func (s sources) Revision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return s.revision(ctx, id, rev, off, length, sink)
}
