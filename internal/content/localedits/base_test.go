package localedits

import (
	"bytes"
	"testing"
	"time"
)

func TestReadOfAnEditedFileFetchesItsBase(t *testing.T) {
	t.Parallel()
	d := randomDrive(256<<10, 105)
	dir := t.TempDir()
	k := openOver(t, dir, d, d.stream, nil)
	it := k.fromDrive(t, d)

	if err := k.Changes.MakeDirty(it, false, nil, time.Time{}); err != nil {
		t.Fatal(err)
	}
	k.Changes.AddWriter(k.item(t, it.Ino))
	k.write(t, it.Ino, 100000, "edit")
	want := bytes.Clone(d.content)
	copy(want[100000:], "edit")
	got := make([]byte, 20000)
	if n, err := k.Read(t.Context(), k.item(t, it.Ino), got, 90000); err != nil || n != len(got) {
		t.Fatalf("read %d of %d bytes around the edit: %v", n, len(got), err)
	}
	if !bytes.Equal(got, want[90000:110000]) {
		t.Fatal("a read around the edit differs")
	}
	k.Changes.CloseWriter(it.Ino)
	if lacks, err := k.Bases.LacksBase(t.Context(), k.Bases.Local(k.item(t, it.Ino))); err != nil || !lacks {
		t.Fatalf("scenario not built: before the restart the file lacks none of its base (%v)", err)
	}
	k = restartedOver(t, k, dir, d, d.stream)
	if got := k.whole(t, it.Ino); !bytes.Equal(got, want) {
		t.Fatal("after a restart the edited file reads different")
	}
	if got := k.sent(t, it.Ino); !bytes.Equal(got, want) {
		t.Fatal("an upload sends other bytes than the edited file")
	}
}
