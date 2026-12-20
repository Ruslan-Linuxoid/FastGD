package roothelper

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"

	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

type watchStand struct {
	copyStand

	enc    *json.Encoder
	clock  *clock.Fake
	events chan WatchEvent

	barriers string
	made     *int
	barrier  *string
	told     chan WatchEvent
}

func newWatchStand(t *testing.T) watchStand {
	t.Helper()
	return newWatchStandOf(t, func(*testHelper) {})
}

func newWatchStandOf(t *testing.T, set func(*testHelper)) watchStand {
	t.Helper()
	s := newCopyStand(t)
	s.put(t, map[string]string{"a.txt": "a"})
	clk := clock.NewFake(time.Unix(1, 0))
	s.th.watchClock = clk
	set(s.th)
	barriers := filepath.Join(s.th.outside, "barriers")
	if err := os.Mkdir(barriers, 0o755); err != nil {
		t.Fatal(err)
	}
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	go func() { _ = s.th.serveWatch(theirs) }()
	w := watchStand{copyStand: s, enc: json.NewEncoder(ours), clock: clk, events: make(chan WatchEvent, 16),
		barriers: barriers, made: new(int), barrier: new(string), told: make(chan WatchEvent, 4)}
	go w.decode(ours)
	return w
}

func (w watchStand) decode(conn io.Reader) {
	dec := json.NewDecoder(conn)
	for {
		var ev WatchEvent
		if dec.Decode(&ev) != nil {
			return
		}
		if filepath.Dir(ev.Root) == w.barriers {
			w.told <- ev
			continue
		}
		w.events <- ev
	}
}

func (w watchStand) watch(t *testing.T, root string) {
	t.Helper()
	w.roots(t, root)
}

func (w watchStand) roots(t *testing.T, places ...string) {
	t.Helper()
	w.rootsOf(t, filepath.Join(w.th.mountPoint, "Work", "Docs"), places...)
}

func (w watchStand) rootsOf(t *testing.T, source string, places ...string) {
	t.Helper()
	*w.made++
	barrier := filepath.Join(w.barriers, strconv.Itoa(*w.made))
	if err := os.Mkdir(barrier, 0o755); err != nil {
		t.Fatal(err)
	}
	*w.barrier = barrier
	req := watch.Request{}
	for _, p := range append(places, barrier) {
		req.Roots = append(req.Roots, WatchRoot{Root: p, Source: source})
	}
	if err := w.enc.Encode(req); err != nil {
		t.Fatal(err)
	}
	w.toldOf(barrier)
}

func (w watchStand) pass(t *testing.T) {
	t.Helper()
	w.clock.Advance(watch.TellEvery)
	for len(w.told) > 0 {
		<-w.told
	}
	at := w.clock.Now()
	if err := os.Chtimes(*w.barrier, at, at); err != nil {
		t.Fatal(err)
	}
	w.toldOf(*w.barrier)
}

func (w watchStand) toldOf(barrier string) {
	for {
		if ev := <-w.told; ev.Root == barrier {
			return
		}
	}
}

func (w watchStand) next(t *testing.T) WatchEvent {
	t.Helper()
	for {
		select {
		case ev := <-w.events:
			return ev
		default:
		}
		w.pass(t)
	}
}

func (w watchStand) changes(t *testing.T) []WatchEvent {
	t.Helper()
	w.pass(t)
	w.pass(t)
	var got []WatchEvent
	for len(w.events) > 0 {
		got = append(got, <-w.events)
	}
	return got
}

func TestTheWatchOfABackupTellsOfItsChanges(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.watch(t, w.place)

	w.next(t)
	w.put(t, map[string]string{"a.txt": "changed"})
	if ev := w.next(t); ev.Root != w.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
	if err := os.Mkdir(filepath.Join(w.place, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.changes(t)
	w.put(t, map[string]string{"sub/b.txt": "b"})
	if got := w.changes(t); len(got) == 0 || got[0].Root != w.place {
		t.Fatalf("a write in a folder made after the watch began told %+v", got)
	}
}

func TestTheWatchOfAPlaceOfAnotherUserIsRefused(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.th.owner = os.Getuid() + 1
	w.watch(t, w.place)
	if ev := w.next(t); ev.Error == "" {
		t.Fatalf("the watch of a place of another user told %+v", ev)
	}
}

func TestTheWatchOfAnUnapprovedPlaceIsRefused(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "helper", "places.json")
	w := newWatchStandOf(t, func(th *testHelper) { th.places = rootfiles.Places{Path: path, Owner: os.Getuid()} })
	w.watch(t, w.place)
	if ev := w.next(t); !strings.Contains(ev.Error, "not approved") {
		t.Fatalf("the watch of an unapproved place told %+v", ev)
	}
}

func TestAPlaceOfTooManyFoldersIsNotWatched(t *testing.T) {
	t.Parallel()
	w := newWatchStandOf(t, func(th *testHelper) { th.watchLimit = 3 })
	for _, dir := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(w.place, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.watch(t, w.place)
	if ev := w.next(t); !strings.Contains(ev.Error, "more than 3 folders") {
		t.Fatalf("the watch of a place of four folders told %+v", ev)
	}
}
