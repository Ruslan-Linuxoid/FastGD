//go:build testhooks

package localedits

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func cachedFromDrive(t *testing.T, k kept, d *inDrive) stored.Item {
	t.Helper()
	it := k.fromDrive(t, d)
	if err := k.clean.Fetch(t.Context(), cleanFile(it), [][2]int64{{0, it.Size}}); err != nil {
		t.Fatal(err)
	}
	if whole, err := k.clean.Whole(it.Ino, it.Size); err != nil || !whole {
		t.Fatalf("scenario not built: the cache holds the file whole %v, %v", whole, err)
	}
	return it
}

func TestASwapNotDoneLeavesACleanSourceClean(t *testing.T) {
	t.Parallel()
	d := &inDrive{id: "1abc", content: []byte("new content")}
	k := openOver(t, t.TempDir(), d, d.stream, nil)
	src := cachedFromDrive(t, k, d)

	target := k.created(t, "2def", "t.bin", []byte("old content"))
	done, _, err := k.Recorder.Swap(t.Context(), src, target, false, func(stored.Ino) bool { return false },
		func(stored.Item, stored.Item) error {
			t.Error("the rows of a swap that is not done changed")
			return nil
		})
	if done || err != nil {
		t.Fatalf("the swap ended done %v, %v; want not done", done, err)
	}
	if now := k.item(t, src.Ino); now.ContentLocal() {
		t.Error("a swap not done made the clean source a file changed here")
	}
}

func TestASwapMakesACleanSourceOneChangedHere(t *testing.T) {
	t.Parallel()
	d := &inDrive{id: "1abc", content: []byte("new content")}
	k := openOver(t, t.TempDir(), d, d.stream, nil)
	src := cachedFromDrive(t, k, d)
	target := k.fromDrive(t, &inDrive{id: "2def", content: []byte("old content")})
	local := false
	_, _, err := k.Recorder.Swap(t.Context(), src, target, false, func(stored.Ino) bool { return false },
		func(now, _ stored.Item) error {
			local = now.ContentLocal()
			return errRows
		})
	if err == nil {
		t.Fatal("the swap ended with no error of its rows")
	}
	if !local {
		t.Error("the rows changed while the source was clean")
	}
}
