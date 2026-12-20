package watch

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

type Host interface {
	Open(r Root) (p Place, fd int, err error)

	Limit() int

	Clock() clock.Clock

	BeforeWatch()

	Bound(name string) bool

	Code(err error) string

	Temp(name string) bool
}

type Place struct {
	Name     string
	Dev, Ino uint64
	UID      int
}

func (w *watcher) openPlace(host Host, root string) (int, error) {
	wr := w.roots[root]
	r, fd, err := host.Open(Root{Root: root, Source: wr.source})
	if err != nil {
		return -1, err
	}
	if r.Dev != wr.r.Dev || r.Ino != wr.r.Ino {
		closeFD(fd)
		return -1, fmt.Errorf("%s: the path names another folder than the one watched", root)
	}
	return fd, nil
}

const beneath = unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_XDEV

func openWatched(place int, rel string) (int, error) {
	if rel == "." {
		return unix.Dup(place)
	}
	return openBelow(place, rel)
}

func openBelow(place int, rel string) (int, error) {
	return unix.Openat2(place, rel, &unix.OpenHow{
		Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW, Resolve: beneath})
}

func OwnDir(fd, uid int) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR || int(st.Uid) != uid {
		return errors.New("not a folder of the owner of the mount")
	}
	return nil
}

func closeFD(fd int) { _ = unix.Close(fd) }
