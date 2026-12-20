package watch

import (
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAFolderMadeInAPlaceReplacedIsNotLookedForInTheOther(t *testing.T) {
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
	w.set(s.host, s.roots(Root{Root: s.place, Source: source}))
	ws.next(t)
	before := s.place + ".before"
	if err := os.Rename(s.place, before); err != nil {
		t.Fatal(err)
	}
	s.put(t, map[string]string{"sub/b.txt": "b"})
	ws.next(t)
	if err := os.Mkdir(filepath.Join(before, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	refused := false
	for _, ev := range ws.told(t) {
		refused = refused || ev.Root == s.place && strings.Contains(ev.Error, "another folder")
	}
	if !refused {
		t.Fatal("a folder made in the place watched is looked for in the folder put in its place")
	}
	s.put(t, map[string]string{"sub/c.txt": "c"})
	if got := ws.told(t); len(got) != 0 {
		t.Fatalf("a write in the folder put in place of the place is told of: %+v", got)
	}
}
