package quota

import (
	"bytes"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func stand(t *testing.T) (*Quota, *database.Store, *clock.Fake) {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	c := clock.NewFake(time.Unix(1_700_000_000, 0))
	lim := Limits{MaxChildren: 2, MaxDepth: 3, DailyUpload: 100, FreeUnits: 1000, FreeBytes: 1000}
	return New(store, c, lim, slog.New(slog.DiscardHandler)), store, c
}

func TestRoomIsWhatTheDailyLimitAndTheStorageLeave(t *testing.T) {
	t.Parallel()
	q, _, c := stand(t)
	file := stored.Item{ID: "f", Kind: drivekinds.KindFile, RExists: true}
	q.CountUpload(60)
	if err := q.Room(file, 0, 40, 0); err != nil {
		t.Fatalf("a write that fits what the day leaves: %v", err)
	}
	if err := q.Room(file, 0, 41, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatalf("a write past what the day leaves: %v, want EROFS", err)
	}
	if err := q.Room(file, 0, 30, 20); !errors.Is(err, syscall.EROFS) {
		t.Fatalf("a write that passes the day with the bytes that wait: %v, want EROFS", err)
	}
	if err := q.Room(file, 50, 10, 1000); err != nil {
		t.Fatalf("a change that cuts the file down: %v", err)
	}
	c.Advance(QuotaWindow + time.Minute)
	if err := q.Room(file, 0, 100, 0); err != nil {
		t.Fatalf("a write a day after the uploads: %v", err)
	}
	if err := q.Keep(driveapi.Quota{Limit: 1000, Usage: 950}); err != nil {
		t.Fatal(err)
	}
	if err := q.Room(file, 0, 51, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatalf("a write past the free space of Drive: %v, want EROFS", err)
	}
	if total, free := q.StatFs(); total != 1000 || free != 50 {
		t.Errorf("df shows %d bytes with %d free, want 1000 with 50", total, free)
	}
}

func TestARefusalOfUploadsOutlivesARestart(t *testing.T) {
	t.Parallel()
	q, store, c := stand(t)
	file := stored.Item{ID: "f", Kind: drivekinds.KindFile, RExists: true}
	q.Refuse("Drive answered that its storage is full")
	if err := q.Room(file, 0, 1, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatalf("a write after a refusal of uploads: %v, want EROFS", err)
	}
	if why, ok, err := store.GetState(statekeys.UploadsRefused); err != nil || !ok || why == "" {
		t.Fatalf("the status keeps the refusal %q, %v, %v", why, ok, err)
	}
	again := New(store, c, Limits{DailyUpload: 100}, slog.New(slog.DiscardHandler))
	if err := again.LoadRefusal(); err != nil {
		t.Fatal(err)
	}
	if err := again.Room(file, 0, 1, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatalf("a write after a restart with the refusal kept: %v, want EROFS", err)
	}
	again.AcceptedBytes(0)
	if err := again.Room(file, 0, 1, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatalf("a write after an upload of no bytes: %v, want EROFS", err)
	}
	again.AcceptedBytes(1)
	if err := again.Room(file, 0, 1, 0); err != nil {
		t.Fatalf("a write after an upload that went through: %v", err)
	}
	if _, ok, _ := store.GetState(statekeys.UploadsRefused); ok {
		t.Error("the status keeps the refusal after an upload went through")
	}
}

func TestARefusedSignInIsKeptUntilDriveTakesACall(t *testing.T) {
	t.Parallel()
	q, store, _ := stand(t)
	q.SignedOut(errors.New("the network is down"))
	if _, ok, _ := store.GetState(statekeys.LoginNeeded); ok {
		t.Fatal("an error of the network is kept as a refused sign-in")
	}
	q.SignedOut(driveerrors.ErrLoginExpired)
	if _, ok, _ := store.GetState(statekeys.LoginNeeded); !ok {
		t.Fatal("a refused sign-in is not kept for the status")
	}
	q.SignedIn()
	if _, ok, _ := store.GetState(statekeys.LoginNeeded); ok {
		t.Error("the need to sign in stays once Drive took a call")
	}
}

func TestARefusedDownloadIsKeptUntilItGoesThrough(t *testing.T) {
	t.Parallel()
	q, store, _ := stand(t)
	q.NoteDownload("a", driveerrors.ErrDownloadQuota)
	if id, ok, _ := keptRefusal(store, statekeys.DownloadRefused); !ok || id != "a" {
		t.Fatalf("the status keeps the refused download %q, %v", id, ok)
	}
	q.NoteDownload("b", nil)
	if _, ok, _ := keptRefusal(store, statekeys.DownloadRefused); !ok {
		t.Fatal("a download of another file dropped the refusal")
	}
	q.NoteDownload("a", nil)
	if _, ok, _ := keptRefusal(store, statekeys.DownloadRefused); ok {
		t.Error("the refusal stays once the file downloaded")
	}
}

func TestQuotaOfAnOlderBuildHasNoFiles(t *testing.T) {
	t.Parallel()
	store := quotaStore(t, "100 40")
	limit, usage, _, filesKnown, ok, _ := keptQuota(store)
	if !ok || limit != 100 || usage != 40 || filesKnown {
		t.Fatalf("the old quota reads as %d %d, files known %v, ok %v", limit, usage, filesKnown, ok)
	}
	if err := store.SetState(statekeys.Quota, "100 40 30"); err != nil {
		t.Fatal(err)
	}
	if _, _, files, filesKnown, ok, _ := keptQuota(store); !ok || !filesKnown || files != 30 {
		t.Fatalf("the quota reads files %d, known %v, ok %v", files, filesKnown, ok)
	}
}

func quotaStore(t *testing.T, v string) *database.Store {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.SetState(statekeys.Quota, v); err != nil {
		t.Fatal(err)
	}
	return store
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

type logStand struct {
	q     *Quota
	store *database.Store
	clock *clock.Fake
	lines *logLines
	lim   Limits
}

func logged(t *testing.T, lim Limits) *logStand {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s := &logStand{store: store, clock: clock.NewFake(time.Unix(1_700_000_000, 0)), lines: &logLines{}, lim: lim}
	s.restart()
	return s
}

func (s *logStand) restart() {
	s.q = New(s.store, s.clock, s.lim, slog.New(slog.NewTextHandler(s.lines, nil)))
}
