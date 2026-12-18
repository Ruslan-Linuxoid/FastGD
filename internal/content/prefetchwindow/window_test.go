package prefetchwindow

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
)

func TestWindowCapIsBoundedByTheCacheShare(t *testing.T) {
	const mib = 1 << 20
	if got := Cap(4*mib, 1<<40, 1.0/8); got != 4*mib {
		t.Errorf("cap under the cache share = %d, want the amount", got)
	}
	if got := Cap(512*mib, 64*mib, 1.0/8); got != 8*mib {
		t.Errorf("cap bounded by the cache = %d, want an eighth", got)
	}
}

func TestWindowOfNoSeriesIsNone(t *testing.T) {
	var w Window
	for _, r := range [][2]int64{{0, 4096}, {1 << 20, 1<<20 + 4096}, {300, 900}, {8 << 20, 9 << 20}, {0, 4096}} {
		if got := w.Plan(r[0], r[1], true, 1<<30); got.Len() != 0 {
			t.Fatalf("the read %v prefetches %v", r, got)
		}
	}
}

func TestWindowOfASeriesForwardGrowsQuadratically(t *testing.T) {
	var w Window
	const read, limit = 64 << 10, 4 << 20
	w.Plan(0, read, true, limit)
	for n := int64(1); n <= 8; n++ {
		w.Plan(n*read, (n+1)*read, false, limit)
		if want := min(read*n*n, limit); w.size != want {
			t.Fatalf("after %d reads of the series the Window is %d, want %d", n, w.size, want)
		}
	}
}

func TestWindowOfASeriesBackwardGoesBefore(t *testing.T) {
	var w Window
	const read = 64 << 10
	w.Plan(5*read, 6*read, true, 1<<30)
	if got := w.Plan(4*read, 5*read, true, 1<<30); got != (sparse.Span{Off: 3 * read, End: 4 * read}) {
		t.Fatalf("the second read backward prefetches %v", got)
	}
	got := w.Plan(3*read, 4*read, false, 1<<30)
	if got.Off != 0 || got.End != 3*read {
		t.Fatalf("the third read backward prefetches %v, want the bytes before it cut at the start", got)
	}
}

func TestWindowAtTheCapGoesOutOncePerHalfWindow(t *testing.T) {
	var w Window
	const limit, read = 1 << 20, 64 << 10
	windows := 0
	for off := int64(0); off < 64<<20; off += read {
		s := w.Plan(off, off+read, true, limit)
		if s.Len() > limit {
			t.Fatalf("a Window of %d past the cap %d", s.Len(), limit)
		}
		if s.Len() > 0 {
			windows++
		}
	}
	if windows > 64+5 {
		t.Fatalf("a sequential read of 64 MiB sent %d windows", windows)
	}
}

func TestWindowTakesReadsOutOfOrder(t *testing.T) {
	var w Window
	const limit = 1 << 20
	w.Plan(0, 128<<10, true, limit)
	w.Plan(128<<10, 256<<10, true, limit)

	w.Plan(320<<10, 384<<10, true, limit)
	n := w.n
	if n != 2 {
		t.Fatalf("a read within the planned bytes took the series to %d, want 2", n)
	}
	w.Plan(256<<10, 320<<10, true, limit)
	if w.n != n {
		t.Fatalf("a read the kernel handed over late took the series from %d to %d", n, w.n)
	}

	w.Plan(4<<20, 4<<20+64<<10, true, limit)
	if w.n != 0 {
		t.Fatalf("a jump past the plan keeps the series at %d", w.n)
	}
}

func TestWindowOfALongSeriesStaysAtTheCap(t *testing.T) {
	if got := grown(1<<40, 1<<20, 1<<30); got != 1<<30 {
		t.Fatalf("a long series grows a Window of %d, want the cap", got)
	}
	if got := grown(64<<10, 3, 1<<30); got != 9*64<<10 {
		t.Fatalf("a series of three steps of 64 KiB grows a Window of %d", got)
	}
}

func TestWindowShrinksToALowerCap(t *testing.T) {
	var w Window
	for off := int64(0); w.size < 1<<20; off += 64 << 10 {
		w.Plan(off, off+64<<10, true, 1<<20)
	}
	if w.Plan(w.far, w.far+64<<10, false, 256<<10); w.size != 256<<10 {
		t.Fatalf("after the cap fell to 256 KiB the Window is %d", w.size)
	}
}

func TestSharedCapDividesTheWindowAmongTheFiles(t *testing.T) {
	for _, c := range []struct {
		limit int64
		files int
		want  int64
	}{
		{4 << 20, 1, 4 << 20},
		{4 << 20, 2, 2 << 20},

		{4 << 20, 3, 1396736},
		{3 * sparse.Page(), 2, sparse.Page()},

		{2 * sparse.Page(), 5, sparse.Page()},
	} {
		if got := Shared(c.limit, c.files); got != c.want {
			t.Errorf("%d bytes among %d files give %d, want %d", c.limit, c.files, got, c.want)
		}
	}
}
