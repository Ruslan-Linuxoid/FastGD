package watch

import (
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
)

type mountTable struct {
	fd     int
	events int16
	check  chan struct{}

	buf []byte
}

func openMountTable() mountTable {
	fd, err := unix.Open("/proc/self/mountinfo", unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return mountTable{fd: -1}
	}
	return mountTable{fd: fd, events: unix.POLLPRI}
}

func (t mountTable) drain() {
	_, _ = unix.Seek(t.fd, 0, 0)
	for {
		if n, err := unix.Read(t.fd, t.buf); n <= 0 || err != nil {
			return
		}
	}
}

func (t mountTable) changed() {
	t.drain()
	select {
	case t.check <- struct{}{}:
	default:
	}
}

func (t mountTable) close() {
	if t.fd >= 0 {
		closeFD(t.fd)
	}
}

const lookFor = 5 * time.Second

func (w *watcher) checkMounts(host Host, quit <-chan struct{}, paths pathLook) {
	var check mountcheck.Checker
	for {
		select {
		case <-quit:
			return
		case <-w.table.check:
			w.mu.Lock()
			places := make([]mountcheck.Place, 0, len(w.roots))
			for name, wr := range w.roots {
				places = append(places, mountcheck.Place{Name: name, Dev: wr.r.Dev, Ino: wr.r.Ino})
			}
			log, within := w.log, w.within
			w.mu.Unlock()
			if moved, ok := check.Moved(places, paths, within, quit, log); ok {
				w.remounted(host, moved)
			}
		}
	}
}

type pathLook = mountcheck.Paths

func (w *watcher) remounted(host Host, moved []mountcheck.Place) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range moved {
		wr, ok := w.roots[p.Name]
		if !ok || wr.r.Dev != p.Dev || wr.r.Ino != p.Ino || host.Bound(p.Name) {
			continue
		}
		w.drop(p.Name)
		if err := w.add(host, Root{Root: p.Name, Source: wr.source}); err != nil {
			w.tell(Event{Root: p.Name, Error: err.Error(), Code: host.Code(err)})
			continue
		}
		w.changed(p.Name)
	}
}
