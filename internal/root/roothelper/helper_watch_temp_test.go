package roothelper

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheWatchTellsNothingOfTheFileOfACopy(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.watch(t, w.place)

	w.next(t)
	temp := filepath.Join(w.place, copyTemp+"ABCDEFGH2345")
	if err := os.WriteFile(temp, []byte("copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(temp); err != nil {
		t.Fatal(err)
	}
	if got := w.changes(t); len(got) != 0 {
		t.Fatalf("the watch told %+v of the file of a copy", got)
	}
	w.put(t, map[string]string{"a.txt": "changed"})
	if ev := w.next(t); ev.Root != w.place {
		t.Fatalf("the watch told %+v", ev)
	}
}

func TestTheWatchTellsOfAFileOfTheOwnerNamedAsTheHelpers(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.watch(t, w.place)
	w.next(t)
	if err := os.WriteFile(filepath.Join(w.place, ".fastgd-notes.txt"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ev := w.next(t); ev.Root != w.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
}
