package sparse

import (
	"slices"
	"testing"
)

func TestGaps(t *testing.T) {
	ss := Spans{{10, 20}, {30, 40}, {40, 50}}
	cases := []struct {
		want Span
		gaps []Span
	}{
		{Span{0, 10}, []Span{{0, 10}}},
		{Span{0, 60}, []Span{{0, 10}, {20, 30}, {50, 60}}},
		{Span{12, 18}, nil},
		{Span{15, 35}, []Span{{20, 30}}},
		{Span{30, 50}, nil},
		{Span{45, 55}, []Span{{50, 55}}},
	}
	for _, c := range cases {
		if got := ss.Gaps(c.want); !slices.Equal(got, c.gaps) {
			t.Errorf("gaps(%v) = %v, want %v", c.want, got, c.gaps)
		}
	}
	if got := (Spans{}).Gaps(Span{0, 5}); !slices.Equal(got, []Span{{0, 5}}) {
		t.Errorf("gaps of nothing = %v", got)
	}
}

func TestAddAndJoin(t *testing.T) {
	var ss Spans
	for _, s := range []Span{{40, 50}, {0, 10}, {10, 20}, {30, 40}} {
		ss.Add(s)
	}
	if !slices.Equal(ss, Spans{{0, 10}, {10, 20}, {30, 40}, {40, 50}}) {
		t.Fatalf("add keeps %v", ss)
	}
	if got := ss.Joined(); !slices.Equal(got, Spans{{0, 20}, {30, 50}}) {
		t.Fatalf("joined = %v", got)
	}
}

func TestPageSpan(t *testing.T) {
	if got := PageSpan(5000, 5001, 1<<20); got != (Span{4096, 8192}) {
		t.Errorf("PageSpan = %v", got)
	}
	if got := PageSpan(5000, 9000, 6000); got != (Span{4096, 6000}) {
		t.Errorf("PageSpan at the end of the file = %v", got)
	}
}

func TestPortionIsWholeUnitsAndNoLessThan256KiB(t *testing.T) {
	t.Parallel()
	const kib = 1 << 10
	for unit, want := range map[int64]int64{
		4 * kib: 256 * kib, 64 * kib: 256 * kib, 128 * kib: 256 * kib, 256 * kib: 256 * kib,
		96 * kib: 288 * kib, 384 * kib: 384 * kib, 1024 * kib: 1024 * kib, 16 * 1024 * kib: 16 * 1024 * kib,
	} {
		if got := PortionOf(unit); got != want {
			t.Errorf("with units of %d bytes the portion is %d, want %d", unit, got, want)
		}
	}
}
