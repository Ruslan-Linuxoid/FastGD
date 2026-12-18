package contentcache

import (
	"testing"
	"time"
)

func TestSmallFilesOutliveLargeOnes(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		small := make([]File, 0, 3)
		for i := range 3 {
			small = append(small, s.put("small"+string(rune('0'+i)), randomBytes(16*kib, uint64(240+i))))
		}
		large := s.put("large", randomBytes(800*kib, 243))
		last := s.put("last", randomBytes(300*kib, 244))
		s.start()

		for _, f := range small {
			s.readClosed(f)
		}
		s.readClosed(large)
		s.readClosed(last)
		time.Sleep(evictionTime)
		if s.cached(large) != 0 {
			t.Fatal("the large file outlived the small ones")
		}
		for i, f := range append(small, last) {
			if s.cached(f) == 0 {
				t.Fatalf("file %d went before the large file", i)
			}
		}
	})
}

func TestOftenReadFilesOutliveIdleOnes(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		f, _ := s.files(3, 400*kib)
		s.start()

		for range 6 {
			s.readClosed(f[0])
		}
		s.readClosed(f[1])
		s.readClosed(f[2])
		time.Sleep(evictionTime)
		if s.cached(f[0]) != 400*kib || s.cached(f[1]) != 0 {
			t.Fatalf("f0, read six times, has %d bytes cached, f1, read once since, %d", s.cached(f[0]), s.cached(f[1]))
		}
	})
}

func TestTheOrderOfEvictionStartsAnewAfterARestart(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		f, _ := s.files(3, 400*kib)
		s.start()
		for range 6 {
			s.readClosed(f[0])
		}
		s.readClosed(f[1])
		s.restart()
		s.readClosed(f[2])
		time.Sleep(evictionTime)

		if s.cached(f[0]) != 0 || s.cached(f[1]) != 400*kib {
			t.Fatalf("after a restart f0 has %d bytes cached, f1 %d: the order of the run before was kept",
				s.cached(f[0]), s.cached(f[1]))
		}
	})
}

func TestAnEvictedFileComesBackWithItsHits(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		f, _ := s.files(3, 400*kib)
		s.start()
		for range 6 {
			s.readClosed(f[0])
		}

		for range 10 {
			s.readClosed(f[1])
			s.readClosed(f[2])
		}
		time.Sleep(evictionTime)
		if s.cached(f[0]) != 0 {
			t.Fatal("scenario not built: f0 was not evicted")
		}

		s.readClosed(f[0])
		time.Sleep(evictionTime)
		if s.cached(f[0]) != 400*kib {
			t.Fatal("f0, downloaded again after six reads, went as a file read once")
		}
	})
}
