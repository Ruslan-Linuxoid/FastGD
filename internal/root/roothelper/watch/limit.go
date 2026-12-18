package watch

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const maxWatchedDirs = 65536

type manyDirsError int

func (e manyDirsError) Error() string {
	return fmt.Sprintf("the place holds more than %d folders and is not watched", int(e))
}

func (w *watcher) addWatch(root string, fd int, rel string) error {
	wd, err := unix.InotifyAddWatch(w.ifd, "/proc/self/fd/"+strconv.Itoa(fd), watchEvents|unix.IN_ONLYDIR)
	if err != nil {
		return err
	}
	if _, seen := w.dirs[wd]; !seen && w.counts[root] >= w.limit {
		_, _ = unix.InotifyRmWatch(w.ifd, uint32(wd))
		return manyDirsError(w.limit)
	}

	d, seen := w.dirs[wd]
	switch {
	case !seen:
		w.counts[root]++
		w.dirs[wd] = watchedDir{root: root, rel: rel}
	case d.root == root && d.rel != rel:
		w.moved(root, d.rel, rel)
	case d.root != root && !slices.ContainsFunc(w.shared[wd], func(s watchedDir) bool { return s.root == root }):
		w.shared[wd] = append(w.shared[wd], watchedDir{root: root, rel: rel})
	}
	return nil
}

func (w *watcher) moved(root, from, to string) {
	for wd, d := range w.dirs {
		if d.root != root {
			continue
		}
		if rest, ok := strings.CutPrefix(d.rel, from); ok && (rest == "" || strings.HasPrefix(rest, "/")) {
			w.dirs[wd] = watchedDir{root: root, rel: to + rest}
		}
	}
}

func (w *watcher) dropWatch(wd int) {
	if d, ok := w.dirs[wd]; ok {
		w.counts[d.root]--
		delete(w.dirs, wd)
	}
	delete(w.shared, wd)
}

func trimNUL(name []byte) []byte {
	for i, c := range name {
		if c == 0 {
			return name[:i]
		}
	}
	return name
}

func (w *watcher) lostEvents(host Host) {
	for root := range w.roots {
		place, err := w.openPlace(host, root)
		if err == nil {
			err = w.watchDir(place, root, ".")
			closeFD(place)
		}
		if err != nil {
			w.tell(Event{Root: root, Error: err.Error(), Code: host.Code(err)})
		}
		w.changed(root)
	}
}

func failedSystem(err error) bool {
	return errors.Is(err, unix.EMFILE) || errors.Is(err, unix.ENFILE) || errors.Is(err, unix.ENOMEM) ||
		errors.Is(err, unix.EIO)
}
