package quota

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestARefusalOfTheSameFileIsWrittenOnceAMinute(t *testing.T) {
	t.Parallel()
	q, store, c := stand(t)
	start := c.Now()
	q.NoteDownload("a", driveerrors.ErrDownloadQuota)
	requireRefusal(t, store, start, "a")
	c.Advance(30 * time.Second)
	q.NoteDownload("a", driveerrors.ErrDownloadQuota)
	requireRefusal(t, store, start, "a")
	q.NoteDownload("b", driveerrors.ErrDownloadQuota)
	requireRefusal(t, store, start.Add(30*time.Second), "b")
	c.Advance(59 * time.Second)
	q.NoteDownload("b", driveerrors.ErrDownloadQuota)
	requireRefusal(t, store, start.Add(30*time.Second), "b")
	c.Advance(time.Second)
	q.NoteDownload("b", driveerrors.ErrDownloadQuota)
	requireRefusal(t, store, start.Add(90*time.Second), "b")
}

func requireRefusal(t *testing.T, store *database.Store, at time.Time, id string) {
	t.Helper()
	v, _, err := store.GetState(statekeys.DownloadRefused)
	if err != nil {
		t.Fatal(err)
	}
	if got, what, ok := stamps.Parse(v); !ok || !got.Equal(at) || what != id {
		t.Fatalf("the database keeps the refusal %q, want %v %s", v, at, id)
	}
}
