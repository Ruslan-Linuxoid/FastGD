package workcopy

import (
	"context"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (m *Copies) TruncateLocal(ctx context.Context, l Local, size int64) error {
	w, fd, err := m.openLocal(ctx, l)
	if err != nil {
		return err
	}
	defer fd.Close()
	ino, id := l.Ino, l.ID
	w.pages.Lock()
	defer w.pages.Unlock()
	if err := fd.Truncate(size); err != nil {
		return fmt.Errorf("truncate %s: %w", id, err)
	}
	m.clean.Changed()
	if size >= w.base {
		return nil
	}

	tail := w.tail && size/page() == w.base/page()
	if !tail {
		if tail, err = tailMissing(fd, size); err != nil {
			w.base, w.tail = size, true
			return fmt.Errorf("%s: %w", id, err)
		}
	}
	w.base, w.tail = size, tail
	if err := m.syncFile.Sync(fd); err != nil {
		return fmt.Errorf("sync %s: %w", id, err)
	}
	return setBase(m.store, ino, size, tail)
}

func (m *Copies) WriteLocal(ctx context.Context, l Local, p []byte, off int64) error {
	w, fd, err := m.openLocal(ctx, l)
	if err != nil {
		return err
	}
	defer fd.Close()
	m.clean.Touched(l.Ino)
	defer m.clean.Changed()
	end := off + int64(len(p))
	if err := m.fillEdges(ctx, w, fd, l, off, end, diskio.Program); err != nil {
		return err
	}
	w.pages.Lock()
	defer w.pages.Unlock()
	if _, err := diskio.WriteAt(fd, p, off, diskio.Program); err != nil {
		return fmt.Errorf("write %s at %d: %w", l.ID, off, err)
	}

	if _, ok := w.tailIn(off, end); ok {
		return m.tailFilled(w, l)
	}
	return nil
}

func (m *Copies) ReadLocal(ctx context.Context, l Local, p []byte, off int64) (int, error) {
	w, fd, err := m.openLocal(ctx, l)
	if err != nil {
		return 0, err
	}
	defer fd.Close()
	fi, err := fd.Stat()
	if err != nil {
		return 0, err
	}
	if off >= fi.Size() || len(p) == 0 {
		return 0, nil
	}
	m.clean.Touched(l.Ino)
	end := min(off+int64(len(p)), fi.Size())
	want := pageSpan(off, end, fi.Size())
	if m.clean.LowDisk() {

		holes, err := w.missing(fd, l.ID, func(int64) span { return want })
		if err != nil {
			return 0, err
		}
		if len(holes) > 0 {
			return 0, contentcache.ErrLowDisk
		}
	}
	if err := m.fillHoles(ctx, w, fd, l, want, diskio.Program); err != nil {
		return 0, err
	}
	if _, err := fd.ReadAt(p[:end-off], off); err != nil {
		return 0, fmt.Errorf("read %s at %d: %w", l.ID, off, err)
	}
	return int(end - off), nil
}

func (m *Copies) LacksBase(ctx context.Context, l Local) (bool, error) {
	w, fd, err := m.openLocal(ctx, l)
	if err != nil {
		return false, err
	}
	defer fd.Close()
	holes, err := w.missing(fd, l.ID, wholeBase)
	if err != nil {
		return false, err
	}
	return len(holes) > 0, nil
}

func (m *Copies) DropBase(ino stored.Ino) error {
	return m.DropBaseIn(ino, func() error { return setBase(m.store, ino, 0, false) })
}

func (m *Copies) DropBaseIn(ino stored.Ino, record func() error) error {
	w := m.working(ino)
	if !w.pages.TryLock() {
		if m.dropping != nil {
			m.dropping()
		}
		w.pages.Lock()
	}
	defer w.pages.Unlock()
	if err := record(); err != nil {
		return err
	}
	w.base, w.tail = 0, false
	return nil
}

func (m *Copies) working(ino stored.Ino) *working {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.copies[ino]
	if w == nil {
		w = &working{}
		m.copies[ino] = w
	}
	return w
}
