package workcopy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"golang.org/x/sys/unix"
)

func (m *Copies) FetchKept(ctx context.Context, f contentcache.File, off, end int64) error {
	kept := keptBase(off, end, f.Size)
	ranges := make([][2]int64, 0, len(kept))
	for _, k := range kept {
		ranges = append(ranges, [2]int64{k.off, k.end})
	}
	if err := m.clean.Fetch(ctx, f, ranges); err != nil {
		return err
	}

	return m.clean.Check(ctx, f)
}

func (m *Copies) FillAround(ctx context.Context, l Local, off, end int64) error {
	w, fd, err := m.openLocal(ctx, l)
	if err != nil {
		return err
	}
	defer fd.Close()
	return m.fillEdges(ctx, w, fd, l, off, end, diskio.Program)
}

func (m *Copies) fillEdges(
	ctx context.Context, w *working, fd *os.File, l Local, off, end int64, who diskio.Who,
) error {
	for _, e := range edges(off, end, w.baseNow()) {
		if err := m.fillHoles(ctx, w, fd, l, e, who); err != nil {
			return err
		}
	}
	return nil
}

func (m *Copies) FillLocal(ctx context.Context, l Local) error {
	w, fd, err := m.openLocal(ctx, l)
	if err != nil {
		return err
	}
	defer fd.Close()
	window := func() int64 { return sparse.PageDown(max(m.clean.WindowCap(), holeFlush())) }
	return w.eachPiece(fd, l.ID, window, func(p span) error {
		if l.BaseGone {
			return ErrBaseGone
		}
		if m.clean.LowDisk() {
			return contentcache.ErrLowDisk
		}
		return m.fillHoles(ctx, w, fd, l, p, diskio.Background)
	})
}

func (w *working) eachPiece(fd *os.File, id string, window func() int64, fill func(span) error) error {
	for {
		holes, err := w.missing(fd, id, wholeBase)
		if err != nil || len(holes) == 0 {
			return err
		}
		for _, h := range holes {
			for off := h.off; off < h.end; {
				p := span{off, min(h.end, off+window())}
				if err := fill(p); err != nil {
					return err
				}
				off = p.end
			}
		}
	}
}

func (m *Copies) fillHoles(ctx context.Context, w *working, fd *os.File, l Local, want span, who diskio.Who) error {
	holes, err := w.missing(fd, l.ID, func(int64) span { return want })
	if err != nil {
		return err
	}
	if len(holes) > 0 && l.BaseGone {
		return ErrBaseGone
	}
	for _, h := range holes {
		if err := m.fillHole(ctx, w, fd, l, h, who); err != nil {
			return err
		}
	}
	return nil
}

func (m *Copies) fillHole(ctx context.Context, w *working, fd *os.File, l Local, h span, who diskio.Who) error {
	held, err := os.CreateTemp(m.clean.Dir(), contentcache.HeldPrefix)
	if err != nil {
		return err
	}
	defer func() {
		held.Close()
		os.Remove(held.Name())
	}()
	got, broke := m.fetchHeld(ctx, held, l, h, who)
	if got == 0 {
		return broke
	}
	if l.SameBase {
		if err := m.SameBase(ctx, l.ID, l.MD5); err != nil {
			return err
		}
	}
	if err := m.copyHeld(w, fd, l, held, h.off, got, who); err != nil {
		return err
	}
	return broke
}

func (m *Copies) fetchHeld(ctx context.Context, held *os.File, l Local, h span, who diskio.Who) (int64, error) {
	from := m.source.Download
	if l.Rev != "" {
		from = m.source.Revision
	}
	var got int64

	broke := from(ctx, l.ID, l.Rev, h.off, h.len(), func(b []byte) error {
		if got+int64(len(b)) > h.len() {
			return fmt.Errorf("%s at %d: more bytes than asked for", l.ID, h.off)
		}
		n, err := diskio.Write(held, b, who)
		got += int64(n)
		return err
	})
	if broke != nil {
		got = sparse.PageDown(got)
	}
	return got, broke
}

func (m *Copies) copyHeld(w *working, fd *os.File, l Local, held *os.File, off, got int64, who diskio.Who) error {
	buf := make([]byte, holeFlush())
	for pos := off; pos < off+got; {
		b := buf[:min(int64(len(buf)), off+got-pos)]
		if _, err := held.ReadAt(b, pos-off); err != nil {
			return fmt.Errorf("%s at %d: %w", l.ID, pos, err)
		}
		m.clean.Changed()
		w.pages.Lock()
		err := writeHoles(fd, b, pos, w.base, who)
		if t, ok := w.tailIn(pos, pos+int64(len(b))); err == nil && ok {
			err = m.putTail(w, fd, l, b[t.off-pos:t.end-pos], t.off, who)
		}
		w.pages.Unlock()
		if err != nil {
			return fmt.Errorf("write %s at %d: %w", l.ID, pos, err)
		}
		pos += int64(len(b))
	}
	return nil
}

func (m *Copies) putTail(w *working, fd *os.File, l Local, b []byte, off int64, who diskio.Who) error {
	if _, err := diskio.WriteAt(fd, b, off, who); err != nil {
		return err
	}
	if err := diskio.DataSync(fd, who); err != nil {
		return err
	}
	return m.tailFilled(w, l)
}

func (w *working) tailIn(off, end int64) (span, bool) {
	t := tailOf(w.base)
	return t, w.tail && off <= t.off && end >= t.end
}

func (m *Copies) tailFilled(w *working, l Local) error {
	if err := setBase(m.store, l.Ino, w.base, false); err != nil {
		return err
	}
	w.tail = false
	return nil
}

func writeHoles(fd *os.File, b []byte, off, base int64, who diskio.Who) error {
	holes, err := holesIn(fd, span{off, min(off+int64(len(b)), base)})
	if err != nil {
		return err
	}
	for _, h := range holes {
		if _, err := diskio.WriteAt(fd, b[h.off-off:h.end-off], h.off, who); err != nil {
			return err
		}
	}
	return nil
}

func holesIn(fd *os.File, s span) ([]span, error) {
	var out []span
	for pos := s.off; pos < s.end; {
		data, err := unix.Seek(int(fd.Fd()), pos, unix.SEEK_DATA)
		if errors.Is(err, syscall.ENXIO) {

			out = append(out, span{pos, s.end})
			break
		}
		if err != nil {
			return nil, err
		}
		if data > pos {
			out = append(out, span{pos, min(data, s.end)})
		}
		if data >= s.end {
			break
		}
		if pos, err = unix.Seek(int(fd.Fd()), data, unix.SEEK_HOLE); err != nil {
			return nil, err
		}
	}
	return out, nil
}
