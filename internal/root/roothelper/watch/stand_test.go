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

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
)

const source = "/mnt/Work/Docs"

type fakeHost struct {
	mu    sync.Mutex
	bound map[string]bool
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
	place string
	host  *fakeHost
}

func newStand(t *testing.T) *stand {
	t.Helper()
	return &stand{place: filepath.Join(t.TempDir(), "copy"), host: &fakeHost{bound: map[string]bool{}}}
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

	events chan Event
}

func (w watchStand) decode(conn io.Reader) {
	dec := json.NewDecoder(conn)
	for {
		var ev Event
		if dec.Decode(&ev) != nil {
			return
		}
		w.events <- ev
	}
}

func (w watchStand) next(t *testing.T, what string) Event {
	t.Helper()
	select {
	case ev := <-w.events:
		return ev
	case <-time.After(10 * time.Second):
		t.Fatalf("no event of %s", what)
	}
	return Event{}
}

func (w watchStand) told() []Event {
	var got []Event
	quiet := time.After(3 * TellEvery)
	for {
		select {
		case ev := <-w.events:
			got = append(got, ev)
		case <-quiet:
			return got
		}
	}
}
