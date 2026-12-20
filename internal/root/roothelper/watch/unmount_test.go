package watch

import (
	"log/slog"
	"net"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAWatchOfAPlaceTheKernelTookOffIsToldAndSetAgain(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.put(t, map[string]string{"a.txt": "a"})
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	w, stop, err := newWatcher(s.host, theirs, mountTable{fd: -1}, hostPaths{h: s.host}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	ws := newWatchStand(s, 16)
	go ws.decode(ours)
	roots := s.roots(Root{Root: s.place, Source: source})
	w.set(s.host, roots)
	ws.next(t)
	w.mu.Lock()
	for wd, d := range w.dirs {
		if d.root == s.place && d.rel == "." {
			_, _ = unix.InotifyRmWatch(w.ifd, uint32(wd))
		}
	}
	w.mu.Unlock()
	if ev := ws.next(t); ev.Root != s.place || ev.Error == "" {
		t.Fatalf("the end of the watch told %+v", ev)
	}

	w.set(s.host, s.roots())
	w.set(s.host, roots)
	ws.next(t)
	ws.put(t, map[string]string{"b.txt": "b"})
	if ev := ws.next(t); ev.Root != s.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
}
