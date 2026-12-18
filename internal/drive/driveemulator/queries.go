package driveemulator

func (e *Emulator) ByPath(path ...string) (File, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	parent, found := e.root, &File{}
	for _, name := range path {
		hits := 0
		for _, id := range e.order {
			f := e.files[id]
			if f != nil && f.Name == name && len(f.Parents) > 0 && f.Parents[0] == parent && !e.Items.trashed(f) {
				found, hits = f, hits+1
			}
		}
		if hits != 1 {
			return File{}, false
		}
		parent = found.ID
	}
	return found.clone(), true
}

func (e *Emulator) All() []File {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []File
	for _, id := range e.order {
		f := e.files[id]
		if f == nil || id == e.root {
			continue
		}
		c := f.bare()
		c.Content = nil
		out = append(out, c)
	}
	return out
}

func (e *Emulator) Children(parent string) []File {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []File
	for _, id := range e.order {
		f := e.files[id]
		if f == nil || len(f.Parents) == 0 || f.Parents[0] != parent || e.Items.trashed(f) {
			continue
		}
		out = append(out, f.clone())
	}
	return out
}

func (e *Emulator) Requests() (out []Request) {
	e.Items.locked(func() { out = append(out, e.requests...) })
	return out
}

func (e *Emulator) ResetRequests() {
	e.Limits.ResetPeaks()
	e.Items.locked(func() { e.requests = nil })
}

func (e *Emulator) Checksum(id string) (string, int64, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	f := e.files[id]
	if f == nil {
		return "", 0, false
	}
	return f.md5, int64(len(f.Content)), true
}
