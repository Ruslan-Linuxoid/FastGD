package contentcache

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (s *stand) pieces(f File) []stored.Piece {
	s.t.Helper()
	ps, err := s.rec.Pieces(f.Ino)
	if err != nil {
		s.t.Fatal(err)
	}
	return ps
}

func (s *stand) holds(f File, off, n int64) bool {
	s.t.Helper()
	for pos := off; pos < off+n; {
		next := pos
		for _, p := range s.pieces(f) {
			if p.Off <= pos && pos < p.Off+p.Len {
				next = p.Off + p.Len
			}
		}
		if next == pos {
			return false
		}
		pos = next
	}
	return true
}

func (s *stand) mediaRanges() []string {
	var out []string
	for _, r := range s.emu.Requests() {
		if r.Query.Get("alt") == "media" {
			out = append(out, r.Range)
		}
	}
	return out
}

func (s *stand) atRest() {
	s.t.Helper()
	waitUntil(s.t, func() bool { return s.cache.Downloading() == 0 })
}

func (s *stand) settled(want int) []string {
	s.t.Helper()
	waitUntil(s.t, func() bool { return len(s.mediaRanges()) >= want })
	s.atRest()
	got := s.mediaRanges()
	slices.Sort(got)
	return got
}

func (s *stand) requestSizes() []int64 {
	s.t.Helper()
	type span struct{ from, to int64 }
	ranges := s.mediaRanges()
	spans := make([]span, 0, len(ranges))
	for _, h := range ranges {
		var x span
		if _, err := fmt.Sscanf(h, "bytes=%d-%d", &x.from, &x.to); err != nil {
			s.t.Fatalf("range %q: %v", h, err)
		}
		spans = append(spans, x)
	}
	slices.SortFunc(spans, func(a, b span) int { return cmp.Compare(a.from, b.from) })
	sizes := make([]int64, len(spans))
	for i, x := range spans {
		if i > 0 && x.from <= spans[i-1].to {
			s.t.Fatalf("downloads overlap: %v and %v", spans[i-1], x)
		}
		sizes[i] = x.to - x.from + 1
	}
	return sizes
}

func rangeHeader(from, to int64) string { return fmt.Sprintf("bytes=%d-%d", from, to-1) }

func cachedBytes(ps []stored.Piece) int64 {
	var n int64
	for _, p := range ps {
		n += p.Len
	}
	return n
}

func requireNoOverlap(t *testing.T, ps []stored.Piece) {
	t.Helper()
	for i := 1; i < len(ps); i++ {
		if ps[i-1].Off+ps[i-1].Len > ps[i].Off {
			t.Fatalf("pieces overlap: %v and %v", ps[i-1], ps[i])
		}
	}
}

func (s *stand) cached(f File) int64 {
	s.t.Helper()
	return cachedBytes(s.pieces(f))
}

func (s *stand) sparse(f File) bool {
	_, err := os.Stat(PathIn(s.dir, f.ID))
	return err == nil
}

func (s *stand) du() int64 {
	s.t.Helper()
	var n int64
	err := filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		var st syscall.Stat_t
		if err := syscall.Stat(p, &st); err != nil {
			return err
		}
		n += st.Blocks * 512
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
	return n
}
