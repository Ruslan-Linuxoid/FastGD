package roothelper

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"

	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

type watchStand struct {
	copyStand

	enc    *json.Encoder
	events chan WatchEvent
}

func newWatchStand(t *testing.T) watchStand {
	t.Helper()
	return newWatchStandOf(t, func(*testHelper) {})
}

func newWatchStandOf(t *testing.T, set func(*testHelper)) watchStand {
	t.Helper()
	s := newCopyStand(t)
	s.put(t, map[string]string{"a.txt": "a"})
	set(s.th)
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	go func() { _ = s.th.serveWatch(theirs) }()
	w := watchStand{copyStand: s, enc: json.NewEncoder(ours), events: make(chan WatchEvent, 16)}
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
		w.events <- ev
	}
}

func (w watchStand) watch(t *testing.T, root string) {
	t.Helper()
	source := filepath.Join(w.th.mountPoint, "Work", "Docs")
	if err := w.enc.Encode(watch.Request{Roots: []WatchRoot{{Root: root, Source: source}}}); err != nil {
		t.Fatal(err)
	}
}

func (w watchStand) next(t *testing.T, what string) WatchEvent {
	t.Helper()
	select {
	case ev := <-w.events:
		return ev
	case <-time.After(10 * time.Second):
		t.Fatalf("no event of %s", what)
	}
	return WatchEvent{}
}

func TestTheWatchOfABackupTellsOfItsChanges(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.watch(t, w.place)
	time.Sleep(100 * time.Millisecond)
	w.put(t, map[string]string{"a.txt": "changed"})
	if ev := w.next(t, "a write"); ev.Root != w.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
	if err := os.Mkdir(filepath.Join(w.place, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.next(t, "a folder made")
	time.Sleep(2 * watch.TellEvery)
	for len(w.events) > 0 {
		<-w.events
	}
	w.put(t, map[string]string{"sub/b.txt": "b"})
	if ev := w.next(t, "a write in the folder made"); ev.Root != w.place {
		t.Fatalf("the watch told %+v", ev)
	}
}

func TestTheWatchOfAPlaceOfAnotherUserIsRefused(t *testing.T) {
	t.Parallel()
	w := newWatchStand(t)
	w.th.owner = os.Getuid() + 1
	w.watch(t, w.place)
	if ev := w.next(t, "the refusal"); ev.Error == "" {
		t.Fatalf("the watch of a place of another user told %+v", ev)
	}
}

func TestTheWatchOfAnUnapprovedPlaceIsRefused(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "helper", "places.json")
	w := newWatchStandOf(t, func(th *testHelper) { th.places = rootfiles.Places{Path: path, Owner: os.Getuid()} })
	w.watch(t, w.place)
	if ev := w.next(t, "the refusal"); !strings.Contains(ev.Error, "not approved") {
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
	if ev := w.next(t, "the refusal"); !strings.Contains(ev.Error, "more than 3 folders") {
		t.Fatalf("the watch of a place of four folders told %+v", ev)
	}
}
