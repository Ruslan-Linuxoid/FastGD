package upload_test

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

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
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

type stand struct {
	*upload.Uploads

	t     *testing.T
	emu   *driveemulator.Emulator
	drive *driveapi.Client
	clock *clock.Fake
	dir   string

	sessionFrom  int64
	transferTime time.Duration
	chunk        func(step string) error

	recover func(step string) error

	store   *database.Store
	cache   *contentcache.Cache
	local   *localcontent.Content
	edits   *localedits.Files
	seals   *encryption.Policy
	shown   *kernelview.View
	queue   *actionqueue.Queue
	changes *drivechanges.Changes
	settles *conflicts.Resolver
	open    *writers

	log *logged
}

type writers struct {
	mu sync.Mutex
	n  map[stored.Ino]int
}

func (w *writers) Opened(ino stored.Ino) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.n[ino] > 0
}

func (w *writers) add(ino stored.Ino, d int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.n[ino] += d
}

func onStand(t *testing.T, test func(t *testing.T, s *stand)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		clk := clock.NewFake(testenv.Epoch())
		emu := driveemulator.New(driveemulator.WithClock(clk))
		s := &stand{t: t, emu: emu, clock: clk, dir: t.TempDir(), open: &writers{n: map[stored.Ino]int{}},
			log: &logged{}}
		s.through(testenv.Traced(inprocess.Transport(emu)))
		t.Cleanup(s.close)
		test(t, s)
	})
}

func (s *stand) through(tr http.RoundTripper) {
	s.t.Helper()
	cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator",
		Limits: testenv.Limits(), HTTPClient: &http.Client{Transport: tr}})
	if err != nil {
		s.t.Fatal(err)
	}
	s.drive = cl
}

func (s *stand) openParts() {
	s.t.Helper()
	t := s.t
	store, err := database.Open(filepath.Join(s.dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(s.log)
	s.store, s.queue = store, actionqueue.New()
	s.shown = kernelview.New(filetree.New(store), log)
	if s.seals, err = encryption.NewPolicy(store, encryption.Access{}, s.queue, s.dir, driveapi.FieldsMark(),
		log); err != nil {
		t.Fatal(err)
	}
	limits := quota.New(store, s.clock, quota.Limits{}, log)
	var changes *drivechanges.Changes
	if s.cache, err = contentcache.New(contentcache.Options{Dir: filepath.Join(s.dir, "content"), Records: store.Content(),
		Queue: s.queue, Source: downloadFunc(s.download), Log: log, Size: 1 << 30, Clock: s.clock}); err != nil {
		t.Fatal(err)
	}
	s.local = localcontent.New(s.cache.Slots())
	s.edits = localedits.Open(localedits.Options{Disk: s.cache, Local: s.local, Store: store.Local(),
		Marks: store.Local(), Drive: s.drive,
		Source: sources{s.download, s.drive.StreamRevision}, Clock: s.clock, Log: log, Queue: s.queue}, s.recover)
	resolver := conflicts.New(conflicts.Options{Store: store, Cache: s.cache, Local: s.local, Edits: s.edits,
		Shown:  s.shown,
		Opened: s.open, Log: log, Clock: s.clock, Drive: s.drive, Seals: s.seals.Kept, Queue: s.queue}, nil)
	s.settles = resolver
	s.Uploads = upload.New(upload.Options{Store: store, Cache: s.cache, Local: s.local, Edits: s.edits, Seals: s.seals,
		Limits: limits, Shown: s.shown, Conflicts: resolver, Opened: s.open, Drive: s.drive, Clock: s.clock,
		Log: log, Queue: s.queue, ResumableFrom: s.sessionFrom, TransferTime: s.transferTime, Chunk: s.chunk})
	changes = drivechanges.New(drivechanges.Options{Store: store, Cache: s.cache, Edits: s.edits, Seals: s.seals,
		Limits: limits, Shown: s.shown, Conflicts: resolver, Trust: recovery.NewTrust(s.dir, log),
		Drive: s.drive, FieldsMark: driveapi.FieldsMark(), Clock: s.clock, Log: log, Queue: s.queue}, nil)
	s.changes = changes
}

func (s *stand) download(ctx context.Context, id, _ string, off, length int64, sink func([]byte) error) error {
	return s.drive.Stream(ctx, id, off, length, sink)
}

func (s *stand) start() {
	s.t.Helper()
	s.openParts()
	if err := s.changes.InitialLoad(context.Background()); err != nil {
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
	s.openParts()

	requeue := func() error { return s.Rows().RequeueSending() }
	for _, step := range []func() error{requeue, s.Rows().SeedOps, s.edits.Recover} {
		if err := step(); err != nil {
			s.t.Fatal(err)
		}
	}
}

func (s *stand) poll() {
	s.t.Helper()
	if err := s.changes.PollChanges(context.Background()); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stand) round() int { return s.roundIn(context.Background()) }

func (s *stand) roundIn(ctx context.Context) int {
	if !s.seals.Ready() {
		_ = s.changes.PollChanges(ctx)
	}
	var wg sync.WaitGroup
	n := s.StartRound(ctx, upload.EmptyIdle, &wg)
	wg.Wait()
	return n
}

func (s *stand) uploadAll() {
	s.t.Helper()
	for i := 0; ; i++ {
		if i > 30 {
			s.t.Fatal("uploads never settle")
		}
		s.clock.Advance(20 * time.Minute)
		if s.round() == 0 {
			return
		}
	}
}

func (s *stand) startWith(size int, seed uint64) []byte {
	content := testenv.RandomBytes(size, seed)
	s.fromDrive("f.bin", content)
	s.start()
	s.emu.ResetRequests()
	return content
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
