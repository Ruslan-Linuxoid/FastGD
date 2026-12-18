package drivechanges

import (
	"log/slog"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestATimeOfAPollNotWrittenIsWrittenByTheNext(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "meta.db")
	store, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	at := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	f := &Changes{store: store, seals: &encryption.Policy{}, clock: at, log: slog.New(slog.DiscardHandler)}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	f.notePoll()
	if f.pollSaved.Load() != 0 {
		t.Fatal("a time not written counts as written")
	}
	reopened, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	f.store = reopened
	f.notePoll()
	got, ok, err := reopened.GetState(statekeys.LastPoll)
	if err != nil || !ok || got != strconv.FormatInt(at.Now().UnixNano(), 10) {
		t.Errorf("the next poll wrote %q, %v, %v; want the time of the poll", got, ok, err)
	}
}
