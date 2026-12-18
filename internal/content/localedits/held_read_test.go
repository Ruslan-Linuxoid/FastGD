package localedits

import (
	"context"
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestTheRowOfABaseIsReadOnlyHeldInTheQueue(t *testing.T) {
	t.Parallel()
	k := open(t)
	err := k.store.PutItems([]stored.Item{{ID: "1f", Kind: drivekinds.KindFile, Name: "f.bin", Parent: "root",
		Size: 4, MD5: sumOf([]byte("base")), Rev: "r1", Version: 1}})
	if err != nil {
		t.Fatal(err)
	}
	it, err := k.store.ByID("1f")
	if err != nil {
		t.Fatal(err)
	}
	applying, err := k.q.Acquire(context.Background(), false, actionqueue.Apply, actionqueue.File(uint64(it.Ino)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, _, err := k.Bases.settledClean(ctx, it.Ino); !errors.Is(err, context.Canceled) {
		t.Fatalf("a read interrupted while a poll applies: %v, read %q", err, got.ID)
	}
	applying.Done()
	if err := k.q.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _, err := k.Bases.settledClean(context.Background(), it.Ino); !errors.Is(err, actionqueue.ErrStopped) {
		t.Fatalf("a read after the queue stopped: %v, read %q", err, got.ID)
	}
}
