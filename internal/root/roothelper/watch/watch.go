package watch

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

type Root struct {
	Root   string `json:"root"`
	Source string `json:"source"`
}

type Request struct {
	Roots []Root `json:"roots"`
}

type Event struct {
	Root  string `json:"root"`
	Error string `json:"error,omitempty"`

	Code string `json:"code,omitempty"`
}

const watchEvents = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MODIFY | unix.IN_CLOSE_WRITE | unix.IN_MOVED_FROM |
	unix.IN_MOVED_TO | unix.IN_ATTRIB | unix.IN_DELETE_SELF | unix.IN_MOVE_SELF

const TellEvery = 500 * time.Millisecond

const eventsRead = 64 << 10

type watcher struct {
	ifd   int
	clock clock.Clock

	limit int

	mu  sync.Mutex
	enc *json.Encoder

	roots map[string]watchedRoot
	dirs  map[int]watchedDir

	table mountTable

	shared map[int][]watchedDir

	counts map[string]int

	told map[string]time.Time
	held map[string]bool

	refused refusedFolders

	log    *slog.Logger
	within time.Duration
}

type watchedRoot struct {
	r      Place
	source string
}

type watchedDir struct {
	root string
	rel  string
}

func newWatcher(host Host, conn io.Writer, table mountTable, paths pathLook, log *slog.Logger) (
	w *watcher, stop func(), err error,
) {
	ifd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, nil, fmt.Errorf("inotify: %w", err)
	}
	table.buf = make([]byte, eventsRead)
	w = &watcher{ifd: ifd, clock: clock.Real{}, limit: cmp.Or(host.Limit(), maxWatchedDirs), enc: json.NewEncoder(conn),
		dirs: map[int]watchedDir{}, shared: map[int][]watchedDir{}, told: map[string]time.Time{}, held: map[string]bool{},
		counts: map[string]int{}, roots: map[string]watchedRoot{}, table: table,
		refused: refusedFolders{seen: map[string]bool{}, log: log, every: BackupEvery}, log: log,
		within: lookFor}
	if stop, err = w.reading(host, paths); err != nil {
		closeFD(ifd)
		return nil, nil, err
	}
	return w, stop, nil
}

func (w *watcher) add(host Host, wr Root) error {
	r, fd, err := host.Open(wr)
	if err != nil {
		return err
	}
	defer closeFD(fd)
	w.roots[wr.Root] = watchedRoot{r: r, source: wr.Source}
	if err := w.watchDir(fd, wr.Root, "."); err != nil {
		w.drop(wr.Root)
		return err
	}
	return nil
}

func (w *watcher) watchDir(place int, root, rel string) error {
	r := w.roots[root].r
	fd, err := openWatched(place, rel)
	if failedSystem(err) {
		return fmt.Errorf("%s: open %s: %w", r.Name, rel, err)
	}
	if err != nil {

		return nil
	}
	dir := os.NewFile(uintptr(fd), rel)
	defer dir.Close()
	if err := OwnDir(fd, r.UID); err != nil {
		w.refused.tell(r, rel, err)
		return nil
	}
	if err := w.addWatch(root, fd, rel); err != nil {
		return fmt.Errorf("%s: watch %s: %w", r.Name, rel, err)
	}
	names, err := dir.Readdirnames(-1)
	if failedSystem(err) {
		return fmt.Errorf("%s: read %s: %w", r.Name, rel, err)
	}
	for _, name := range names {
		var st unix.Stat_t
		if unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR {
			continue
		}
		if err := w.watchDir(place, root, path.Join(rel, name)); err != nil {
			return err
		}
	}
	return nil
}

func (w *watcher) event(host Host, wd int, mask uint32, name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if mask&unix.IN_Q_OVERFLOW != 0 {
		w.lostEvents(host)
		return
	}
	d, ok := w.dirs[wd]
	if _, watched := w.roots[d.root]; !ok || !watched || host.Temp(name) {
		return
	}

	others := w.shared[wd]
	if w.folderEvent(host, wd, d, mask, name) {
		w.changed(d.root)
		for _, o := range others {
			w.changed(o.root)
		}
	}
}

func (w *watcher) folderEvent(host Host, wd int, d watchedDir, mask uint32, name string) bool {
	switch {
	case d.rel == "." && mask&(unix.IN_IGNORED|unix.IN_UNMOUNT|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF) != 0:
		w.rootEvent(wd, d.root, mask)
		return false
	case mask&unix.IN_IGNORED != 0:
		w.dropWatch(wd)
		return false
	case mask&unix.IN_ISDIR != 0 && mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 && name != "":
		w.madeDir(host, wd, d, name)
	}
	return true
}

func (w *watcher) madeDir(host Host, wd int, d watchedDir, name string) {
	for _, h := range append([]watchedDir{d}, w.shared[wd]...) {
		place, err := w.openPlace(host, h.root)
		if err == nil {
			err = w.watchDir(place, h.root, path.Join(h.rel, name))
			closeFD(place)
		}
		if err != nil {
			w.tell(Event{Root: h.root, Error: err.Error(), Code: host.Code(err)})
		}
	}
}

func (w *watcher) rootEvent(wd int, root string, mask uint32) {
	why := "the place of the backup went away or moved"
	if mask&(unix.IN_IGNORED|unix.IN_UNMOUNT) != 0 {
		why = "the watch of the place ended, as its disk was unmounted"
	}
	if mask&unix.IN_MOVE_SELF == 0 {
		w.dropWatch(wd)
	}
	w.tell(Event{Root: root, Error: why})
}

func (w *watcher) changed(root string) {
	since := w.clock.Since(w.told[root])
	if since >= TellEvery {
		w.told[root] = w.clock.Now()
		w.tell(Event{Root: root})
		return
	}
	if w.held[root] {
		return
	}
	w.held[root] = true
	w.clock.AfterFunc(TellEvery-since, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if _, watched := w.roots[root]; !w.held[root] || !watched {
			return
		}
		w.held[root] = false
		w.told[root] = w.clock.Now()
		w.tell(Event{Root: root})
	})
}

func (w *watcher) tell(ev Event) {
	if err := w.enc.Encode(ev); err != nil {
		return
	}
}
