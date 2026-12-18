package roothelper

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"

	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func (w watchStand) roots(t *testing.T, places ...string) {
	t.Helper()
	source := filepath.Join(w.th.mountPoint, "Work", "Docs")
	req := watch.Request{}
	for _, p := range places {
		req.Roots = append(req.Roots, WatchRoot{Root: p, Source: source})
	}
	if err := w.enc.Encode(req); err != nil {
		t.Fatal(err)
	}
}

func (w watchStand) told() []WatchEvent {
	var got []WatchEvent
	quiet := time.After(3 * watch.TellEvery)
	for {
		select {
		case ev := <-w.events:
			got = append(got, ev)
		case <-quiet:
			return got
		}
	}
}

func TestAPlaceAddedLeavesTheWatchOfTheOthers(t *testing.T) {
	t.Parallel()
	var sets atomic.Int32
	var w watchStand
	w = newWatchStandOf(t, func(th *testHelper) {
		th.fault = on(stepBeforeWatch, func(string) {
			if sets.Add(1) == 3 {
				w.put(t, map[string]string{"b.txt": "while the other is added"})
			}
		})
	})
	other := filepath.Join(w.th.outside, "other")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	w.roots(t, w.place)
	w.next(t, "the change of the place as its watch is set")
	w.roots(t, w.place, other)
	if got := w.told(); len(got) != 1 || got[0].Root != other {
		t.Fatalf("adding a place told %+v, want the change of %s alone", got, other)
	}
	third := filepath.Join(w.th.outside, "third")
	if err := os.Mkdir(third, 0o755); err != nil {
		t.Fatal(err)
	}
	w.roots(t, w.place, other, third)
	got := map[string]int{}
	for _, ev := range w.told() {
		got[ev.Root]++
	}
	if got[w.place] == 0 || got[third] != 1 || got[other] != 0 {
		t.Fatalf("adding a place while one changed told %v", got)
	}
}

func TestAPlaceRefusedGivenAgainIsTriedAlone(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	gone := filepath.Join(w.th.outside, "gone")
	for round, want := range []int{1, 0} {
		w.roots(t, w.place, gone)
		var changes, refusals int
		for _, ev := range w.told() {
			switch {
			case ev.Root == gone && ev.Error != "":
				refusals++
			case ev.Root == w.place && ev.Error == "":
				changes++
			default:
				t.Fatalf("round %d: the watch told %+v", round, ev)
			}
		}
		if refusals != 1 || changes != want {
			t.Fatalf("round %d: %d refusals and %d changes of the place watched, want 1 and %d",
				round, refusals, changes, want)
		}
	}
}

func TestAPlaceGivenWithAnotherFolderIsWatchedAgain(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.roots(t, w.place)
	w.next(t, "the change of the place as its watch is set")
	req := watch.Request{Roots: []WatchRoot{{Root: w.place, Source: filepath.Join(w.th.mountPoint, "Work")}}}
	if err := w.enc.Encode(req); err != nil {
		t.Fatal(err)
	}
	if got := w.told(); len(got) != 1 || got[0].Root != w.place || got[0].Error != "" {
		t.Fatalf("the place given with another folder told %+v", got)
	}
}

func TestAFolderTwoPlacesHoldStaysWatchedForTheOneLeft(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	inner := filepath.Join(w.place, "inner")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	w.roots(t, w.place, inner)
	w.told()
	w.roots(t, inner)
	w.told()
	w.put(t, map[string]string{"inner/b.txt": "b"})
	if ev := w.next(t, "a write in the folder of the place left"); ev.Root != inner || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
}

func TestAChangeInAFolderTwoPlacesHoldIsToldToBoth(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	inner := filepath.Join(w.place, "inner")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	w.roots(t, w.place, inner)
	w.told()
	w.put(t, map[string]string{"inner/b.txt": "b"})
	got := map[string]int{}
	for _, ev := range w.told() {
		got[ev.Root]++
	}
	if got[w.place] == 0 || got[inner] == 0 {
		t.Fatalf("a write in the folder both places hold told %v", got)
	}
}

func TestAFolderMadeInAFolderTwoPlacesHoldIsWatchedForBoth(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	inner := filepath.Join(w.place, "inner")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	w.roots(t, w.place, inner)
	w.told()
	if err := os.Mkdir(filepath.Join(inner, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.told()
	w.put(t, map[string]string{"inner/sub/c.txt": "c"})
	got := map[string]int{}
	for _, ev := range w.told() {
		got[ev.Root]++
	}
	if got[w.place] == 0 || got[inner] == 0 {
		t.Fatalf("a write in the folder made told %v", got)
	}
}
