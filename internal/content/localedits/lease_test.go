//go:build testhooks

package localedits

import (
	"context"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestAFirstChangeKeepsItsBaseFromEviction(t *testing.T) {
	d := &inDrive{id: "id-a", content: make([]byte, 3*page())}
	k := openOver(t, t.TempDir(), d, d.stream, nil)
	it := k.fromDrive(t, d)
	evictable := func() bool {
		v, _, ok := k.q.Victim(actionqueue.Evict, []actionqueue.Object{actionqueue.File(uint64(it.Ino))})
		v.Done()
		return ok
	}
	during := true
	k.BeforeFetch(func() { during = evictable() })
	if err := k.Changes.Truncate(context.Background(), it, page()); err != nil {
		t.Fatal(err)
	}
	if during {
		t.Fatal("eviction may take the file while the base of its first change is fetched")
	}
	if !evictable() {
		t.Fatal("the lease of the first change outlives it")
	}
}
