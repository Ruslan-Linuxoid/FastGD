package sparse

import (
	"cmp"
	"slices"
	"sync/atomic"
)

const DefaultUnit = 4 << 10

var unit atomic.Int64

func Page() int64 {
	if u := unit.Load(); u != 0 {
		return u
	}
	return DefaultUnit
}

func HoleUnit() int64 { return Page() }

const leastPortion = 256 << 10

func Portion() int64 { return PortionOf(Page()) }

func PortionOf(unit int64) int64 { return (leastPortion + unit - 1) / unit * unit }

type Span struct {
	Off, End int64
}

func (s Span) Len() int64 { return s.End - s.Off }

func (s Span) Holds(at int64) bool { return at >= s.Off && at <= s.End }

func PageSpan(off, end, size int64) Span {
	return Span{Off: PageDown(off), End: min(size, PageUp(end))}
}

type Spans []Span

func (ss Spans) Search(pos int64) (int, bool) {
	return slices.BinarySearchFunc(ss, pos, func(s Span, pos int64) int {
		if s.End <= pos {
			return -1
		}
		if s.Off > pos {
			return 1
		}
		return 0
	})
}

func (ss Spans) At(pos int64) (Span, bool) {
	if i, ok := ss.Search(pos); ok {
		return ss[i], true
	}
	return Span{}, false
}

func (ss Spans) Gaps(want Span) []Span {
	var out []Span
	pos := want.Off
	i, _ := ss.Search(want.Off)
	for ; i < len(ss) && ss[i].Off < want.End && pos < want.End; i++ {
		if ss[i].Off > pos {
			out = append(out, Span{pos, min(ss[i].Off, want.End)})
		}
		pos = max(pos, ss[i].End)
	}
	if pos < want.End {
		out = append(out, Span{pos, want.End})
	}
	return out
}

func (ss Spans) Covers(want Span) bool { return want.Len() <= 0 || len(ss.Gaps(want)) == 0 }

func (ss *Spans) Add(s Span) {
	i, _ := slices.BinarySearchFunc(*ss, s.Off, func(x Span, off int64) int { return cmp.Compare(x.Off, off) })
	*ss = slices.Insert(*ss, i, s)
}

func (ss Spans) Index(s Span) int {
	if i, _ := ss.Search(s.Off); i < len(ss) && ss[i] == s {
		return i
	}
	return -1
}

func (ss *Spans) Remove(s Span) {
	if i := ss.Index(s); i >= 0 {
		*ss = slices.Delete(*ss, i, i+1)
	}
}

func (ss Spans) Joined() Spans {
	var out Spans
	for _, s := range ss {
		if n := len(out); n > 0 && out[n-1].End == s.Off {
			out[n-1].End = s.End
			continue
		}
		out = append(out, s)
	}
	return out
}

func PageUp(n int64) int64 { return (n + Page() - 1) / Page() * Page() }

func PageDown(n int64) int64 { return n / Page() * Page() }

func (ss Spans) BytesOn() int64 {
	var n int64
	for _, s := range ss {
		n += PageUp(s.Len())
	}
	return n
}

func PieceSpan(off, n int64) Span { return Span{off, off + n} }
