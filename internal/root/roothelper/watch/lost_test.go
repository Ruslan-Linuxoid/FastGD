package watch

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func watchedStand(t *testing.T, files map[string]string) (*watcher, watchStand) {
	t.Helper()
	s := newStand(t)
	s.put(t, files)
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	w, stop, err := newWatcher(s.host, theirs, mountTable{fd: -1}, hostPaths{h: s.host}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	ws := watchStand{stand: s, events: make(chan Event, 16)}
	go ws.decode(ours)
	w.set(s.host, []Root{{Root: s.place, Source: source}})
	ws.next(t, "the change of the place as its watch is set")
	return w, ws
}

func TestAFolderMovedWithinThePlaceIsWatchedUnderItsNewPath(t *testing.T) {
	t.Parallel()
	_, ws := watchedStand(t, map[string]string{"a/c/f.txt": "f"})
	if err := os.Rename(filepath.Join(ws.place, "a"), filepath.Join(ws.place, "b")); err != nil {
		t.Fatal(err)
	}
	ws.told()
	for _, dir := range []string{"b/x", "b/c/y"} {
		if err := os.Mkdir(filepath.Join(ws.place, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		ws.told()
		ws.put(t, map[string]string{dir + "/g.txt": "g"})
		if got := ws.told(); len(got) == 0 {
			t.Fatalf("a write in %s, made after its folder moved, is told of by nothing", dir)
		}
	}
}

func TestAnOverflowWatchesTheFoldersMadeWhileTheEventsWereLost(t *testing.T) {
	t.Parallel()
	w, ws := watchedStand(t, map[string]string{"a.txt": "a"})
	if err := os.Mkdir(filepath.Join(ws.place, "n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ws.told()
	w.mu.Lock()
	for wd, d := range w.dirs {
		if d.rel == "n" {
			_, _ = unix.InotifyRmWatch(w.ifd, uint32(wd))
			w.dropWatch(wd)
		}
	}
	w.mu.Unlock()
	w.event(ws.host, -1, unix.IN_Q_OVERFLOW, "")
	ws.told()
	ws.put(t, map[string]string{"n/f.txt": "f"})
	if got := ws.told(); len(got) == 0 {
		t.Fatal("a write in a folder made while the events were lost is told of by nothing")
	}
}

func TestAFailureOfTheSystemIsNoFolderLeftOut(t *testing.T) {
	t.Parallel()
	for err, want := range map[error]bool{
		fmt.Errorf("open: %w", unix.EMFILE): true, unix.ENFILE: true, unix.ENOMEM: true, unix.EIO: true,
		unix.EACCES: false, unix.ENOENT: false, errors.New("other"): false,
	} {
		if got := failedSystem(err); got != want {
			t.Errorf("failedSystem(%v) = %v", err, got)
		}
	}
}
