package roothelper

import (
	"errors"
	"io"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"
)

type WatchRoot = watch.Root

type WatchEvent = watch.Event

const BackupEvery = watch.BackupEvery

func (h *helper) serveWatch(conn io.ReadWriter) error {
	return watch.Serve(watchHost{h: h}, placePaths{h: h}, conn, h.log)
}

type placePaths struct{ h *helper }

func (p placePaths) Same(name string, dev, ino uint64) bool {
	return watchHost(p).Bound(name) || mountcheck.Stat{}.Same(name, dev, ino)
}

type watchHost struct{ h *helper }

func (w watchHost) Open(wr WatchRoot) (watch.Place, int, error) {
	if w.h.owner <= 0 {
		return watch.Place{}, -1, errors.New("the helper watches for no owner: the config names a user other than root")
	}
	mp, err := w.h.mountOf(wr.Source)
	if err != nil {
		return watch.Place{}, -1, err
	}
	w.h.mountPoint = mp
	r, err := w.h.openBackupRoot(wr.Root, w.h.approvedFor(wr.Root, opWatch))
	if err != nil {
		return watch.Place{}, -1, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(r.fd, &st); err != nil {
		r.close()
		return watch.Place{}, -1, err
	}
	return watch.Place{Name: r.name, Dev: st.Dev, Ino: st.Ino, UID: r.uid}, r.fd, nil
}

func (w watchHost) Limit() int { return w.h.watchLimit }

func (w watchHost) Clock() clock.Clock {
	if w.h.watchClock != nil {
		return w.h.watchClock
	}
	return clock.Real{}
}

func (w watchHost) BeforeWatch() { _ = w.h.at(stepBeforeWatch) }

func (w watchHost) Bound(name string) bool { return w.h.binding.Has(name) || w.h.isOurs(name) }

func (watchHost) Code(err error) string { return codeOf(err) }

func (watchHost) Temp(name string) bool { return Temp(name) }
