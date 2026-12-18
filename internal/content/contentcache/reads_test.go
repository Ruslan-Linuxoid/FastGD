package contentcache

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestConcurrentReadsNeverFetchAByteTwice(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		const size = 4 * mib
		content := randomBytes(size, 16)
		f := s.put("f.bin", content)
		s.start()
		s.emu.Media.SetMediaRate(4 * mib)
		s.emu.ResetRequests()
		errs := make(chan error, 8)
		for g := range 8 {
			go func() { errs <- readAtRandom(s, f, content, uint64(g)) }()
		}
		for range 8 {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
		s.atRest()

		s.requestSizes()
		requireNoOverlap(t, s.pieces(f))
	})
}

func readAtRandom(s *stand, f File, content []byte, seed uint64) error {
	r, err := s.cache.Open(f)
	if err != nil {
		return err
	}
	defer r.Close()
	rnd := rand.New(rand.NewPCG(seed, 0))
	for range 20 {
		off := rnd.Int64N(f.Size - 64*kib)
		got, err := s.readAt(r, f, off, 1+rnd.IntN(64*kib))
		if err != nil {
			return err
		}
		if !bytes.Equal(got, content[off:off+int64(len(got))]) {
			return fmt.Errorf("bytes at %d differ from Drive's", off)
		}
	}
	return nil
}

func TestArrivedBytesAreServedBeforeTheWholePiece(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		content := randomBytes(4*mib, 17)
		f := s.put("f.bin", content)
		s.start()
		s.emu.Media.SetMediaRate(512 * kib)
		long, short := s.open(f), s.open(f)
		slow := make(chan time.Duration, 1)
		go func() {
			start := time.Now()
			if _, err := s.readAt(long, f, 0, mib); err != nil {
				t.Error(err)
			}
			slow <- time.Since(start)
		}()
		waitUntil(t, func() bool { return len(s.mediaRanges()) > 0 })
		start := time.Now()
		if got := s.mustRead(short, f, 0, 4*kib); !bytes.Equal(got, content[:4*kib]) {
			t.Fatal("bytes differ from Drive's")
		}
		fast := time.Since(start)
		if whole := <-slow; fast > whole/4 {
			t.Fatalf("the head of a piece came after %v, the whole piece after %v", fast, whole)
		}
	})
}

func TestCacheFileDeletedDuringADownloadServesNoHoles(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		content := randomBytes(4*mib, 18)
		f := s.put("f.bin", content)
		s.start()
		r := s.open(f)
		s.mustRead(r, f, 0, 4*kib)
		waitUntil(t, func() bool { return len(s.pieces(f)) == 1 })

		s.emu.ResetRequests()
		s.emu.Media.SetMediaRate(512 * kib)
		done := make(chan []byte)
		go func() {
			got, err := s.readAt(r, f, 2*mib, 512*kib)
			if err != nil {
				t.Error(err)
			}
			done <- got
		}()
		waitUntil(t, func() bool { return len(s.mediaRanges()) > 0 })
		if err := os.Remove(PathIn(s.dir, f.ID)); err != nil {
			t.Fatal(err)
		}
		if got := <-done; !bytes.Equal(got, content[2*mib:2*mib+512*kib]) {
			t.Fatal("the read under way differs from Drive's")
		}
		s.emu.Media.SetMediaRate(0)
		s.atRest()
		again := s.open(f)
		for _, off := range []int64{0, 2 * mib} {
			if got := s.mustRead(again, f, off, 8*kib); !bytes.Equal(got, content[off:off+8*kib]) {
				t.Fatalf("bytes at %d differ from Drive's after the cache file was deleted", off)
			}
		}
	})
}

func TestScatteredReadsJoinTouchingPieces(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		content := randomBytes(4*mib, 11)
		db, few := s.put("db.sqlite", content), s.put("few.bin", content)
		s.start()

		r := s.open(db)
		s.emu.ResetRequests()
		for i := range 47 {
			off := int64(i) * 16 * kib
			for _, at := range []int64{off, off + 4*kib} {
				if got := s.mustRead(r, db, at, 4*kib); !bytes.Equal(got, content[at:at+4*kib]) {
					t.Fatal("bytes differ from Drive's")
				}
			}

			waitUntil(t, func() bool { return len(s.mediaRanges()) >= 3*(i+1) })
		}

		waitUntil(t, func() bool { return cachedBytes(s.pieces(db)) == 47*12*kib })
		ps := s.pieces(db)
		if len(ps) > 80 {
			t.Fatalf("a file read in 141 pieces keeps %d records", len(ps))
		}
		requireNoOverlap(t, ps)
		if got := s.log.with("touching pieces are joined"); len(got) == 0 || !strings.Contains(got[0], db.ID) {
			t.Fatalf("no warning names the joined file: %q", got)
		}
		rf := s.open(few)
		s.mustRead(rf, few, 0, 4*kib)
		s.mustRead(rf, few, 8*kib, 4*kib)
		waitUntil(t, func() bool { return len(s.pieces(few)) == 2 })
		for _, l := range s.log.with("touching pieces are joined") {
			if strings.Contains(l, few.ID) {
				t.Fatalf("a file of two pieces was joined: %s", l)
			}
		}
	})
}

func TestOnlyWhatWasReadTakesSpace(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		const size = 4 * mib
		f := s.put("movie.bin", randomBytes(size, 12))
		s.start()
		r := s.open(f)
		s.mustRead(r, f, 0, 4*kib)
		s.mustRead(r, f, size-4*kib, 4*kib)
		waitUntil(t, func() bool { return cachedBytes(s.pieces(f)) == 8*kib })
		var st syscall.Stat_t
		if err := syscall.Stat(PathIn(s.dir, f.ID), &st); err != nil {
			t.Fatal(err)
		}
		if used := st.Blocks * 512; used > 8*kib+4*kib {
			t.Fatalf("the head and tail of a %d byte file take %d bytes on disk", size, used)
		}
	})
}
