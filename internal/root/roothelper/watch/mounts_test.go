package watch

import (
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
)

func TestAPlaceIsWatchedAgainWhenTheMountsChange(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.put(t, map[string]string{"a.txt": "a"})
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeFD(pipe[1]) })
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	w, stop, err := newWatcher(s.host, theirs, mountTable{fd: pipe[0], events: unix.POLLIN},
		hostPaths{h: s.host}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	ws := watchStand{stand: s, events: make(chan Event, 16)}
	go ws.decode(ours)
	w.set(s.host, []Root{{Root: s.place, Source: source}})
	ws.next(t, "the change of the place as its watch is set")
	if err := os.Rename(s.place, s.place+".before"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.place, 0o755); err != nil {
		t.Fatal(err)
	}
	ws.next(t, "the folder of the place moved away")
	if _, err := unix.Write(pipe[1], []byte{1}); err != nil {
		t.Fatal(err)
	}
	if ev := ws.next(t, "the change of the place watched again"); ev.Root != s.place || ev.Error != "" {
		t.Fatalf("the change of the mounts told %+v", ev)
	}
	ws.put(t, map[string]string{"b.txt": "b"})
	if ev := ws.next(t, "a write in the folder there now"); ev.Root != s.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
}

func TestAPathThatDoesNotAnswerHoldsNoOtherPlaceNorTheEnd(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.put(t, map[string]string{"a.txt": "a"})
	inner := filepath.Join(s.place, "inner")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeFD(pipe[1]) })
	hung, asked := make(chan struct{}), make(chan struct{}, 1)
	t.Cleanup(func() { close(hung) })
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	w, stop, err := newWatcher(s.host, theirs, mountTable{fd: pipe[0], events: unix.POLLIN},
		hungPath{place: s.place, asked: asked, hung: hung}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	w.mu.Lock()
	w.within = time.Hour
	w.mu.Unlock()
	ws := watchStand{stand: s, events: make(chan Event, 64)}
	go ws.decode(ours)
	source := source
	w.set(s.host, []Root{{Root: s.place, Source: source}, {Root: inner, Source: source}})
	ws.told()
	if _, err := unix.Write(pipe[1], []byte{1}); err != nil {
		t.Fatal(err)
	}
	<-asked
	ws.put(t, map[string]string{"inner/b.txt": "b"})

	for told := false; !told; {
		select {
		case ev := <-ws.events:
			told = ev.Root == inner
		case <-time.After(5 * time.Second):
			t.Fatal("with the path of a place not answering, a write in another is not told of")
		}
	}

	stop()
}

const testLookFor = 50 * time.Millisecond

type hungPath struct {
	place       string
	asked, hung chan struct{}
}

func (p hungPath) Same(name string, _, _ uint64) bool {
	if name == p.place {
		p.asked <- struct{}{}
		<-p.hung
	}
	return true
}

func TestAPlaceBoundAfterTheLookKeepsItsWatch(t *testing.T) {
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
	ws := watchStand{stand: s, events: make(chan Event, 16)}
	go ws.decode(ours)
	w.set(s.host, []Root{{Root: s.place, Source: source}})
	ws.told()
	w.mu.Lock()
	r, wd := w.roots[s.place].r, w.rootWatch(s.place)
	w.mu.Unlock()
	s.host.bind(s.place)
	w.remounted(s.host, []mountcheck.Place{{Name: s.place, Dev: r.Dev, Ino: r.Ino}})
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.rootWatch(s.place) != wd {
		t.Fatal("a place bound after the look at its path is watched anew")
	}
}

func TestAHungPathIsLookedAtOnceOverTheChangesOfTheMounts(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.put(t, map[string]string{"a.txt": "a"})
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeFD(pipe[1]) })
	hung, asked := make(chan struct{}), make(chan struct{}, 2)
	t.Cleanup(func() { close(hung) })
	ours, theirs := net.Pipe()
	t.Cleanup(func() { ours.Close() })
	w, stop, err := newWatcher(s.host, theirs, mountTable{fd: pipe[0], events: unix.POLLIN},
		hungPath{place: s.place, asked: asked, hung: hung}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	log := logLines(make(chan string, 16))
	w.mu.Lock()
	w.log, w.within = slog.New(slog.NewTextHandler(log, nil)), testLookFor
	w.mu.Unlock()
	ws := watchStand{stand: s, events: make(chan Event, 16)}
	go ws.decode(ours)
	w.set(s.host, []Root{{Root: s.place, Source: source}})
	ws.told()
	change := func() {
		if _, err := unix.Write(pipe[1], []byte{1}); err != nil {
			t.Fatal(err)
		}
	}
	change()
	<-asked
	change()
	for {
		select {
		case <-asked:
			t.Fatal("the path that does not answer is looked at again on the next change of the mounts")
		case line := <-log:
			if strings.Contains(line, "still does not answer") {
				return
			}
		}
	}
}

type logLines chan string

func (l logLines) Write(b []byte) (int, error) {
	l <- string(b)
	return len(b), nil
}

func (w *watcher) rootWatch(root string) int {
	for wd, d := range w.dirs {
		if d.root == root && d.rel == "." {
			return wd
		}
	}
	return -1
}
