package contentcache

import (
	"bytes"
	"testing"
	"time"
)

const evictionTime = 11 * time.Second

func (s *stand) files(count, size int) ([]File, [][]byte) {
	fs, content := make([]File, count), make([][]byte, count)
	for i := range fs {
		content[i] = randomBytes(size, uint64(200+i))
		fs[i] = s.put("f"+string(rune('0'+i)), content[i])
	}
	return fs, content
}

func (s *stand) readPart(f File, off int64, n int) []byte {
	s.t.Helper()
	r, err := s.cache.Open(f)
	if err != nil {
		s.t.Fatal(err)
	}
	defer r.Close()
	got := s.mustRead(r, f, off, n)
	waitUntil(s.t, func() bool { return s.holds(f, off, int64(n)) })
	return got
}

func TestLargePiecesReadOnceGoBeforeSmallOnesReadAgain(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = 2 * mib }
		const size = 6 * mib
		content := randomBytes(size, 260)
		video := s.put("video", content)
		s.start()
		for range 3 {
			s.readPart(video, 0, 16*kib)
			s.readPart(video, size-16*kib, 16*kib)
		}
		r, err := s.cache.Open(video)
		if err != nil {
			t.Fatal(err)
		}
		for off := int64(0); off < size; off += 128 * kib {
			s.mustRead(r, video, off, 128*kib)
		}
		waitUntil(t, func() bool { return s.cached(video) == size })
		r.Close()
		time.Sleep(evictionTime)
		s.requireLargestPiecesGone(video, size)
		s.requireReadsAfterEviction(video, content)
	})
}

func TestAnEvictedPieceComesBackWithItsHits(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		const size = 4 * mib
		a, b := s.put("a", randomBytes(size, 261)), s.put("b", randomBytes(size, 262))
		s.start()

		for range 6 {
			s.readPart(a, 0, 400*kib)
		}
		for range 10 {
			s.readPart(a, mib, 400*kib)
			s.readPart(a, 2*mib, 400*kib)
		}
		time.Sleep(evictionTime)
		if s.holds(a, 0, 400*kib) || !s.holds(a, mib, 400*kib) || !s.holds(a, 2*mib, 400*kib) {
			t.Fatalf("scenario not built: %v", s.pieces(a))
		}

		s.readPart(a, 0, 400*kib)
		for range 3 {
			s.readPart(b, 0, 400*kib)
		}
		time.Sleep(evictionTime)
		if !s.holds(a, 0, 400*kib) {
			t.Fatalf("the piece downloaded again after six reads went as one read once: a %v, b %v", s.pieces(a),
				s.pieces(b))
		}
	})
}

func TestManySmallReadsOfAPieceAreOneHit(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		f, _ := s.files(3, 400*kib)
		s.start()
		s.readClosed(f[0])
		r, err := s.cache.Open(f[0])
		if err != nil {
			t.Fatal(err)
		}
		for off := int64(0); off < 400*kib; off += 4 * kib {
			s.mustRead(r, f[0], off, 4*kib)
		}
		r.Close()
		for range 4 {
			s.readClosed(f[1])
		}
		for range 3 {
			s.readClosed(f[2])
		}
		time.Sleep(evictionTime)
		if s.cached(f[0]) != 0 || s.cached(f[1]) != 400*kib || s.cached(f[2]) != 400*kib {
			t.Fatalf("f0, read through twice, has %d bytes cached; f1, read four times, %d; f2, read three times, %d",
				s.cached(f[0]), s.cached(f[1]), s.cached(f[2]))
		}
	})
}

func (s *stand) requireLargestPiecesGone(video File, size int64) {
	s.t.Helper()
	if !s.holds(video, 0, 16*kib) || !s.holds(video, size-16*kib, 16*kib) {
		s.t.Fatalf("the header or the tail, read four times, went before pieces read once: %v", s.pieces(video))
	}

	if n := s.du(); n > 2*mib || n <= mib-4*kib {
		s.t.Fatalf("after the eviction the cache takes %d bytes, want just within 2 MiB", n)
	}
	if !s.sparse(video) || s.holds(video, 3*mib, mib) {
		s.t.Fatalf("the middle of the file is still cached, or its file is gone: %v", s.pieces(video))
	}
}

func (s *stand) requireReadsAfterEviction(video File, content []byte) {
	s.t.Helper()

	s.emu.ResetRequests()
	if got := s.readPart(video, 0, 16*kib); !bytes.Equal(got, content[:16*kib]) {
		s.t.Fatal("the header reads different")
	}
	if got := s.mediaRanges(); len(got) != 0 {
		s.t.Fatalf("the header that stayed was downloaded again: %q", got)
	}
	if got := s.readPart(video, 3*mib, 64*kib); !bytes.Equal(got, content[3*mib:3*mib+64*kib]) {
		s.t.Fatal("the evicted middle reads different")
	}
	if len(s.mediaRanges()) == 0 {
		s.t.Fatal("the evicted middle was read with no download")
	}
}
