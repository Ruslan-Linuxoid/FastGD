package contentcache

import (
	"strings"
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

func (s *stand) roomy() {
	s.tune = func(o *Options) {
		o.Size = 100 * gib
		o.Disk = diskFunc(func() (int64, error) { return 10_000 * gib, nil })
	}
	s.start()
}

func TestATenthOfTheFilesOfDriveBoundsTheLimit(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.roomy()
		if got := s.cache.Room().Limit(); got != 100*gib {
			t.Fatalf("before Drive tells what it holds the limit is %d, want cache_size", got)
		}
		s.cache.SetDriveFiles(50 * gib)
		if got := s.cache.Room().Limit(); got != 5*gib {
			t.Fatalf("with 50 GiB of files in Drive the limit is %d, want 5 GiB", got)
		}
		logged := s.log.with("the cache limit changed")
		if len(logged) == 0 || !strings.Contains(logged[len(logged)-1], "by=drive") {
			t.Fatalf("the log does not tell that Drive set the limit: %q", logged)
		}
		s.cache.SetDriveFiles(200 * gib)
		if got := s.cache.Room().Limit(); got != 20*gib {
			t.Fatalf("with 200 GiB of files in Drive the limit is %d, want 20 GiB", got)
		}
	})
}

func TestASmallDriveLeavesTheCacheOneGiB(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.roomy()
		s.cache.SetDriveFiles(5 * gib)
		if got := s.cache.Room().Limit(); got != gib {
			t.Fatalf("with 5 GiB of files in Drive the limit is %d, want 1 GiB", got)
		}
	})
}

func TestWithoutAnAnswerOfDriveTheDiskBoundsTheLimit(t *testing.T) {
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
