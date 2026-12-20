package recovery_test

import (
	"log/slog"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

type failingPort struct {
	port

	store *database.Store
	fail  error
}

func (p *failingPort) Create(dir stored.Item, name string, kind drivekinds.Kind) (stored.Item, error) {
	it, _ := p.port.Create(dir, name, kind)
	if err := p.store.PutItems([]stored.Item{it}); err != nil {
		return stored.Item{}, err
	}
	return p.store.Lookup(dir.ID, name)
}

func (p *failingPort) TakeContent(src string, it stored.Item, now time.Time, over bool) error {
	if p.fail != nil {
		return p.fail
	}
	return p.port.TakeContent(src, it, now, over)
}

func restoreOnce(t *testing.T, store *database.Store, p recovery.Restorer) bool {
	t.Helper()
	if err := recovery.Restore(store, p, clock.NewFake(time.Unix(0, 0)), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	_, due, err := store.GetState(statekeys.RestoreFrom)
	if err != nil {
		t.Fatal(err)
	}
	return due
}

func TestARestoreCutShortAfterItMadeTheFileGoesOnAtTheNextStart(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	src := inCopy(t, from, stored.Item{ID: fileID, Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root", Size: 5},
		[]byte("local"))
	store := tree(t, filepath.Join(t.TempDir(), "meta.db"), false)
	if err := store.SetState(statekeys.RestoreFrom, from); err != nil {
		t.Fatal(err)
	}
	p := &failingPort{store: store, fail: syscall.ENOSPC}
	if !restoreOnce(t, store, p) {
		t.Fatal("a full disk ended the restoring with the file left in the copy")
	}
	p.fail = nil
	if restoreOnce(t, store, p) {
		t.Fatal("the restoring is due after every file came back")
	}
	if len(p.made) != 1 || len(p.taken) != 1 || p.taken[0].src != src || p.taken[0].over || len(p.lost) != 0 {
		t.Fatalf("the restore made %v, gave content %+v and put %v in Lost and Found; want a.txt made once with the "+
			"content", p.made, p.taken, p.lost)
	}
	if _, kept, _ := store.GetState(statekeys.RestoreMade.Of(fileID)); kept {
		t.Error("the name of the file the restore made outlives the restore")
	}
}

func TestARestoreThatFailsForGoodEnds(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	inCopy(t, from, stored.Item{ID: fileID, Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root"}, nil)
	store := tree(t, filepath.Join(t.TempDir(), "meta.db"), false)
	if err := store.SetState(statekeys.RestoreFrom, from); err != nil {
		t.Fatal(err)
	}
	if restoreOnce(t, store, &failingPort{store: store, fail: syscall.ENAMETOOLONG}) {
		t.Error("a name the mount refuses keeps the restoring due")
	}
}
