package workcopy

import (
	"slices"
	"testing"
)

func TestFirstWriteFetchesWhatItKeeps(t *testing.T) {
	size := 5 * page()
	for _, c := range []struct {
		name     string
		off, end int64
		want     []span
	}{
		{"inside a page", page() + 100, page() + 200, []span{{0, size}}},
		{"whole pages in the middle", page(), 3 * page(), []span{{0, page()}, {3 * page(), size}}},
		{"from inside a page to inside another", page() + 1, 4*page() - 1, []span{{0, 2 * page()}, {3 * page(), size}}},
		{"the start", 0, 2 * page(), []span{{2 * page(), size}}},
		{"up to the end", 2*page() + 5, size, []span{{0, 3 * page()}}},
		{"the whole file", 0, size, nil},
		{"the whole file and more", 0, size + 10, nil},
		{"past the end", size + page(), size + 2*page(), []span{{0, size}}},
		{"right after an end inside a page", size - 100, size, []span{{0, size}}},
		{"no bytes", page(), page(), []span{{0, size}}},
	} {
		if got := keptBase(c.off, c.end, size); !slices.Equal(got, c.want) {
			t.Errorf("%s: a write of [%d, %d) keeps %v, want %v", c.name, c.off, c.end, got, c.want)
		}
	}
	if got := keptBase(0, 10, 0); len(got) != 0 {
		t.Errorf("a write into an empty file keeps %v", got)
	}
}
