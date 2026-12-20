package watch

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
)

const source = "/mnt/Work/Docs"

type fakeHost struct {
	mu    sync.Mutex
	bound map[string]bool
	clock *clock.Fake
}

func (h *fakeHost) Open(r Root) (Place, int, error) {
	fd, err := unix.Open(r.Root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return Place{}, -1, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		closeFD(fd)
		return Place{}, -1, err
	}
	return Place{Name: r.Root, Dev: st.Dev, Ino: st.Ino, UID: os.Getuid()}, fd, nil
}

func (*fakeHost) Limit() int { return 0 }

func (h *fakeHost) Clock() clock.Clock { return h.clock }

func (*fakeHost) BeforeWatch() {}

func (h *fakeHost) Bound(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.bound[name]
}

func (*fakeHost) Code(error) string { return "" }

func (*fakeHost) Temp(string) bool { return false }

func (h *fakeHost) bind(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bound[name] = true
}

type hostPaths struct{ h *fakeHost }

func (p hostPaths) Same(name string, dev, ino uint64) bool {
	return p.h.Bound(name) || mountcheck.Stat{}.Same(name, dev, ino)
}

type stand struct {
	place   string
	barrier string
	host    *fakeHost
}

func newStand(t *testing.T) *stand {
	t.Helper()
	dir := t.TempDir()
	barrier := filepath.Join(dir, "barrier")
	if err := os.Mkdir(barrier, 0o755); err != nil {
		t.Fatal(err)
	}
	return &stand{place: filepath.Join(dir, "copy"), barrier: barrier,
		host: &fakeHost{bound: map[string]bool{}, clock: clock.NewFake(time.Unix(1, 0))}}
}

func (s *stand) roots(rs ...Root) []Root {
	return append([]Root{{Root: s.barrier, Source: source}}, rs...)
}

func (s *stand) put(t *testing.T, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(s.place, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

type watchStand struct {
	*stand

	events   chan Event
	barriers chan Event

	advanced func()
}

func newWatchStand(s *stand, room int) watchStand {
	return watchStand{stand: s, events: make(chan Event, room), barriers: make(chan Event, 4)}
}

func (w watchStand) decode(conn io.Reader) {
	dec := json.NewDecoder(conn)
	for {
		var ev Event
		if dec.Decode(&ev) != nil {
			return
		}
		if ev.Root == w.barrier {
			w.barriers <- ev
			continue
		}
		w.events <- ev
	}
}

func (w watchStand) pass(t *testing.T) {
	t.Helper()
	for len(w.barriers) > 0 {
		<-w.barriers
	}
	w.host.clock.Advance(TellEvery)
	if w.advanced != nil {
		w.advanced()
	}
	at := w.host.clock.Now()
	if err := os.Chtimes(w.barrier, at, at); err != nil {
		t.Fatal(err)
	}
	<-w.barriers
}

func (w watchStand) next(t *testing.T) Event {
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

func (w watchStand) told(t *testing.T) []Event {
	t.Helper()
	w.pass(t)
	w.pass(t)
	var got []Event
	for len(w.events) > 0 {
		got = append(got, <-w.events)
	}
	return got
}
