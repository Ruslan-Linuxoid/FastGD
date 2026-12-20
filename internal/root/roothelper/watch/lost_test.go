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
	ws := newWatchStand(s, 16)
	go ws.decode(ours)
	w.set(s.host, s.roots(Root{Root: s.place, Source: source}))
	ws.next(t)
	return w, ws
}

func TestAFolderMovedWithinThePlaceIsWatchedUnderItsNewPath(t *testing.T) {
	t.Parallel()
	_, ws := watchedStand(t, map[string]string{"a/c/f.txt": "f"})
	if err := os.Rename(filepath.Join(ws.place, "a"), filepath.Join(ws.place, "b")); err != nil {
		t.Fatal(err)
	}
	ws.told(t)
	for _, dir := range []string{"b/x", "b/c/y"} {
		if err := os.Mkdir(filepath.Join(ws.place, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		ws.told(t)
		ws.put(t, map[string]string{dir + "/g.txt": "g"})
		if got := ws.told(t); len(got) == 0 {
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
	ws.told(t)
	w.mu.Lock()
	for wd, d := range w.dirs {
		if d.rel == "n" {
			_, _ = unix.InotifyRmWatch(w.ifd, uint32(wd))
			w.dropWatch(wd)
		}
	}
	w.mu.Unlock()
	w.event(ws.host, -1, unix.IN_Q_OVERFLOW, "")
	ws.told(t)
	ws.put(t, map[string]string{"n/f.txt": "f"})
	if got := ws.told(t); len(got) == 0 {
		t.Fatal("a write in a folder made while the events were lost is told of by nothing")
	}
}

func TestAPassAfterAnOverflowReturns(t *testing.T) {
	t.Parallel()
	w, ws := watchedStand(t, map[string]string{"a.txt": "a"})
	ws.told(t)
	w.event(ws.host, -1, unix.IN_Q_OVERFLOW, "")
	ws.advanced = func() {
		held := <-ws.barriers
		ws.barriers <- held
	}
	ws.pass(t)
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
