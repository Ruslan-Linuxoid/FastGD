package prefetchwindow

import (
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
)

func Cap(amount, limit int64, share float64) int64 {
	return min(amount, int64(float64(limit)*share))
}

func Shared(limit int64, files int) int64 {
	return max(sparse.PageDown(limit/int64(files)), sparse.Page())
}

type Window struct {
	mu sync.Mutex

	prev sparse.Span
	has  bool

	dir int

	n, gained int64

	far int64

	ahead int64
	size  int64
}

func (w *Window) Plan(off, end int64, hit bool, limit int64) sparse.Span {
	w.mu.Lock()
	defer w.mu.Unlock()
	if end <= off || w.reordered(off, end) {
		return sparse.Span{}
	}
	w.step(off, end)
	if w.n == 0 {
		return sparse.Span{}
	}
	w.size = min(max(sparse.PageUp(grown(w.gained/w.n, w.n, limit)), sparse.Page()), limit)
	if !hit {

		w.ahead = w.far
	}
	if w.dir > 0 {
		return w.forward()
	}
	return w.backward()
}

func grown(step, n, limit int64) int64 {
	if step > limit/n/n {
		return limit
	}
	return step * n * n
}

func (w *Window) reordered(off, end int64) bool {
	if w.n == 0 {
		return false
	}
	back := max(w.size, w.prev.Len())
	if w.dir > 0 {
		return end <= w.far && off >= w.far-back
	}
	return off >= w.far && end <= w.far+back
}

func (w *Window) step(off, end int64) {
	dir, gained := w.continuation(off, end)
	w.prev, w.has = sparse.Span{Off: off, End: end}, true
	if dir == 0 {
		w.n, w.gained, w.dir = 0, 0, 0
		return
	}
	if dir != w.dir || w.n == 0 {

		w.n, w.gained, w.dir = 0, 0, dir
		w.far = end
		if dir < 0 {
			w.far = off
		}
		w.ahead = w.far
	}
	w.n++
	w.gained += gained
	if dir > 0 {
		w.far = max(w.far, end)
	} else {
		w.far = min(w.far, off)
	}
}

func (w *Window) continuation(off, end int64) (int, int64) {
	p := w.prev
	switch {
	case !w.has:
		return 0, 0
	case p.Holds(off) && end > p.End:
		return 1, end - p.End
	case w.inPlan(off, end):

		return 1, end - max(off, w.far)
	case p.Holds(end) && off < p.Off:
		return -1, p.Off - off
	}
	return 0, 0
}

func (w *Window) inPlan(off, end int64) bool {
	return w.dir > 0 && w.n > 0 && off > w.prev.End && off < w.ahead && end > w.far
}

func (w *Window) forward() sparse.Span {
	w.ahead = max(w.ahead, w.far)
	if w.ahead-w.far >= w.size/2 {
		return sparse.Span{}
	}
	s := sparse.Span{Off: w.ahead, End: w.ahead + w.size}
	w.ahead = s.End
	return s
}

func (w *Window) backward() sparse.Span {
	w.ahead = min(w.ahead, w.far)
	if w.far-w.ahead >= w.size/2 || w.ahead <= 0 {
		return sparse.Span{}
	}
	s := sparse.Span{Off: max(w.ahead-w.size, 0), End: w.ahead}
	w.ahead = s.Off
	return s
}
