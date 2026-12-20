package watch

func (w *watcher) changed(root string) {
	w.tellHeld()
	since := w.clock.Since(w.told[root])
	if since >= TellEvery {
		w.told[root] = w.clock.Now()
		w.tell(Event{Root: root})
		return
	}
	if _, held := w.held[root]; held {
		return
	}
	w.held[root] = w.told[root].Add(TellEvery)
	w.clock.AfterFunc(TellEvery-since, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.tellHeld()
	})
}

func (w *watcher) tellHeld() {
	now := w.clock.Now()
	for root, end := range w.held {
		if end.After(now) {
			continue
		}
		delete(w.held, root)
		w.told[root] = now
		w.tell(Event{Root: root})
	}
}

func (w *watcher) tell(ev Event) {
	if err := w.enc.Encode(ev); err != nil {
		return
	}
}
