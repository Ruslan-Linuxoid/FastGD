package watch

import (
	"slices"

	"golang.org/x/sys/unix"
)

func (w *watcher) set(host Host, roots []Root) {
	w.mu.Lock()
	defer w.mu.Unlock()
	host.BeforeWatch()
	given := map[string]string{}
	for _, wr := range roots {
		given[wr.Root] = wr.Source
	}
	for name, wr := range w.roots {
		if source, ok := given[name]; !ok || source != wr.source {
			w.drop(name)
		}
	}
	for _, wr := range roots {
		if _, ok := w.roots[wr.Root]; ok {
			continue
		}
		if err := w.add(host, wr); err != nil {
			w.tell(Event{Root: wr.Root, Error: err.Error(), Code: host.Code(err)})
			continue
		}
		w.changed(wr.Root)
	}
}

func (w *watcher) drop(name string) {
	for wd, held := range w.shared {
		if w.shared[wd] = slices.DeleteFunc(held, func(d watchedDir) bool { return d.root == name }); len(w.shared[wd]) == 0 {
			delete(w.shared, wd)
		}
	}
	for wd, d := range w.dirs {
		if d.root != name {
			continue
		}
		if next := w.shared[wd]; len(next) > 0 {
			w.counts[name]--
			w.counts[next[0].root]++
			w.dirs[wd] = next[0]
			if w.shared[wd] = next[1:]; len(w.shared[wd]) == 0 {
				delete(w.shared, wd)
			}
			continue
		}
		_, _ = unix.InotifyRmWatch(w.ifd, uint32(wd))
		w.dropWatch(wd)
	}
	delete(w.roots, name)
	delete(w.counts, name)
	delete(w.told, name)
	delete(w.held, name)
}
