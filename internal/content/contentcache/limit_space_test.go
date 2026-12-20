package contentcache

import (
	"sync/atomic"
	"testing"
	"time"
)

const gib = int64(1) << 30

func (s *stand) onDisk(size int64, free *atomic.Int64) {
	s.tune = func(o *Options) {
		o.Size, o.MinFree = size, 1
		o.Disk = diskFunc(func() (int64, error) { return free.Load(), nil })
	}
}

func TestTheLimitFollowsTheFreeSpace(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		var free atomic.Int64
		free.Store(100 * mib)
		s.onDisk(8*mib, &free)
		f, _ := s.files(6, mib)
		s.start()
		for i := range f {
			s.readClosed(f[i])
		}
		time.Sleep(evictionTime)
		if s.du() < 6*mib {
			t.Fatalf("the cache holds %d bytes of 6 MiB read", s.du())
		}

		free.Store(18 * mib)
		time.Sleep(evictionTime)
		if l := s.cache.Room().Limit(); l >= 6*mib || s.du() > l {
			t.Fatalf("with 18 MiB free the limit is %d and the cache takes %d", l, s.du())
		}
		if len(s.log.with("the cache limit changed")) < 2 {
			t.Fatal("the log does not tell of the new limit")
		}
	})
}

func TestALimitBelowTheLeastWarns(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		var free atomic.Int64
		free.Store(20 << 30)
		s.tune = func(o *Options) {
			o.Size, o.MinLimit = 2<<30, 1<<30
			o.Disk = diskFunc(func() (int64, error) { return free.Load(), nil })
		}
		s.start()
		free.Store(3 << 30)
		time.Sleep(3 * time.Second)
		if len(s.log.with("fell below the least cache_size")) != 1 {
			t.Fatal("a limit below 1 GiB at work does not warn")
		}
	})
}

func TestWhatACrashLeftIsReclaimedTwoMinutesAfterAStart(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		f, _ := s.files(2, 512*kib)
		s.start()
		s.readClosed(f[0])
		s.readClosed(f[1])
		before := s.du()

		if err := s.rec.DeletePieces(f[0].Ino); err != nil {
			t.Fatal(err)
		}
		s.restart()
		time.Sleep(time.Minute)

		s.readClosed(f[1])
		if after := s.du(); after != before {
			t.Fatalf("a minute after the start the cache takes %d bytes, %d before: its directory was gone over early",
				after, before)
		}
		time.Sleep(time.Minute + time.Second)
		if after := s.du(); after >= before || s.sparse(f[0]) || s.cached(f[1]) != 512*kib {
			t.Fatalf("two minutes after the start the cache takes %d bytes, %d before", after, before)
		}
	})
}

func TestTheDiskBoundsTheLimit(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) {
			o.Size = 100 * gib
			o.Disk = diskFunc(func() (int64, error) { return 20 * gib, nil })
		}
		s.start()
		if got, want := s.cache.Room().Limit(), 4*gib; got < want || got > want+gib/10 {
			t.Fatalf("with 20 GiB free on the disk the limit is %d, want a fifth of the disk", got)
		}
	})
}
