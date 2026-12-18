package localedits

import (
	"os"
	"testing"
	"time"
)

func TestATakeUpTakesTheTimeOfTheDiskWithItsSize(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	k := openOver(t, dir, noDrive{t}, nil, nil)
	it := k.opened(t, "f.bin")
	k.write(t, it.Ino, 0, "a")
	if err := k.Persist(k.item(t, it.Ino)); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := k.Keeper.SetMtime(it.Ino, old); err != nil {
		t.Fatal(err)
	}

	k.write(t, it.Ino, 1, "bcd")
	if row := k.item(t, it.Ino); row.Size != 1 || !row.Mtime.Equal(old) {
		t.Fatalf("scenario not built: the row has size %d and time %v", row.Size, row.Mtime)
	}
	fi, err := os.Stat(k.clean.Path(it.ID))
	if err != nil {
		t.Fatal(err)
	}
	k = restartedOver(t, k, dir, noDrive{t}, nil)
	row := k.item(t, it.Ino)
	if row.Size != 4 || !row.Mtime.Equal(DriveTime(fi.ModTime())) {
		t.Errorf("after the start the row has size %d and time %v, want 4 and %v", row.Size, row.Mtime,
			DriveTime(fi.ModTime()))
	}
	if _, mtime, _ := k.Keeper.Seen(it.Ino); !mtime.Equal(row.Mtime) {
		t.Errorf("stat shows the time %v, the row has %v", mtime, row.Mtime)
	}
}
