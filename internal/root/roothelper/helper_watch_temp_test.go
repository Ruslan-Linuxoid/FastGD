package roothelper

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"

	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTheWatchTellsNothingOfTheFileOfACopy(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.watch(t, w.place)

	w.next(t, "the change of the place as the watch is set")
	temp := filepath.Join(w.place, copyTemp+"ABCDEFGH2345")
	if err := os.WriteFile(temp, []byte("copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(temp); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-w.events:
		t.Fatalf("the watch told %+v of the file of a copy", ev)
	case <-time.After(3 * watch.TellEvery):
	}
	w.put(t, map[string]string{"a.txt": "changed"})
	if ev := w.next(t, "a write"); ev.Root != w.place {
		t.Fatalf("the watch told %+v", ev)
	}
}

func TestTheWatchTellsOfAFileOfTheOwnerNamedAsTheHelpers(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.watch(t, w.place)
	w.next(t, "the change of the place as the watch is set")
	if err := os.WriteFile(filepath.Join(w.place, ".fastgd-notes.txt"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ev := w.next(t, "the file of the owner"); ev.Root != w.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
}
