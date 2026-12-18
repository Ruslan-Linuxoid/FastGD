package contentcache

import (
	"bytes"
	"slices"
	"testing"
)

func TestFirstReadFetchesItAlone(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		content := randomBytes(4*mib, 3)
		f := s.put("f.bin", content)
		s.start()
		r := s.open(f)
		s.emu.ResetRequests()
		off := int64(mib + 8*kib)
		if got := s.mustRead(r, f, off, 4*kib); !bytes.Equal(got, content[off:off+4*kib]) {
			t.Fatal("bytes differ from Drive's")
		}
		if got := s.settled(1); !slices.Equal(got, []string{rangeHeader(off, off+4*kib)}) {
			t.Fatalf("a first read downloads %q, want its own bytes alone", got)
		}
		for _, at := range []int64{3 * mib, 64 * kib, 2 * mib} {
			s.mustRead(r, f, at, 4*kib)
		}
		if got := s.settled(4); len(got) != 4 {
			t.Fatalf("four reads at random download %q", got)
		}
		s.emu.ResetRequests()
		s.mustRead(s.open(f), f, off-4*kib, 12*kib)
		got := s.settled(2)
		if !slices.Contains(got, rangeHeader(off-4*kib, off)) || slices.Contains(got, rangeHeader(off, off+4*kib)) {
			t.Fatalf("reading around a piece downloads %q", got)
		}
	})
}

func TestSequentialReadGrowsTheWindowWithTheSeries(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		const size, chunk = 16 * mib, 64 * kib
		content := randomBytes(size, 4)
		f := s.put("video.bin", content)
		other := s.put("other.bin", randomBytes(4*mib, 5))
		s.start()

		s.emu.Media.SetMediaRate(32 * mib)
		r := s.open(f)
		s.emu.ResetRequests()
		var got []byte
		for off := int64(0); off < size; off += chunk {
			got = append(got, s.mustRead(r, f, off, chunk)...)
		}
		if !bytes.Equal(got, content) {
			t.Fatal("the sequential read differs from Drive's")
		}
		requireWindowGrows(t, s.requestSizes(), chunk, size/chunk)

		s.emu.ResetRequests()
		ro := s.open(other)
		s.mustRead(ro, other, 0, 64*kib)
		s.mustRead(ro, other, 64*kib, 64*kib)
		s.mustRead(ro, other, 3*mib, 8*kib)
		if got := s.settled(4); !slices.Contains(got, rangeHeader(3*mib, 3*mib+8*kib)) || len(got) != 4 {
			t.Fatalf("after a jump the reads download %q, want the jump's bytes alone", got)
		}
	})
}

func TestSeriesStartsAgainAfterAClose(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		f := s.put("f.bin", randomBytes(4*mib, 6))
		s.start()
		r, err := s.cache.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		s.mustRead(r, f, 0, 64*kib)
		r.Close()
		s.emu.ResetRequests()
		s.mustRead(s.open(f), f, 64*kib, 64*kib)
		if got := s.settled(1); !slices.Equal(got, []string{rangeHeader(64*kib, 128*kib)}) {
			t.Fatalf("the first read of a new open downloads %q, want its own bytes alone", got)
		}
	})
}

func TestSeriesBackwardFetchesBeforeTheRead(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		f := s.put("f.bin", randomBytes(4*mib, 7))
		s.start()
		r := s.open(f)
		s.emu.ResetRequests()
		for _, off := range []int64{3 * 64 * kib, 2 * 64 * kib} {
			s.mustRead(r, f, off, 64*kib)
		}
		if got := s.settled(3); !slices.Contains(got, rangeHeader(64*kib, 128*kib)) {
			t.Fatalf("a series backward downloads %q, want the bytes before the read", got)
		}
	})
}

func requireWindowGrows(t *testing.T, sizes []int64, chunk, chunks int64) {
	t.Helper()
	if len(sizes) < 3 || sizes[0] != chunk || sizes[1] != chunk {
		t.Fatalf("a sequential read starts with requests of %v", sizes)
	}
	for i := 2; i < len(sizes)-1; i++ {
		if sizes[i] < sizes[i-1] && sizes[i] != slices.Max(sizes[:i]) {
			t.Fatalf("the window went from %d to %d: %v", sizes[i-1], sizes[i], sizes)
		}
	}
	if slices.Max(sizes) < 4*mib || len(sizes) > 14 {
		t.Fatalf("a sequential read of %d chunks made requests of %v", chunks, sizes)
	}
}
