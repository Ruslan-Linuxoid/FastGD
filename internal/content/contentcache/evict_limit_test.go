package contentcache

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestStartNeedsAFifthOfTheSpaceAtLeastTheLeastLimit(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) {
			o.Size, o.MinLimit = 2<<30, 1<<30
			o.Disk = diskFunc(func() (int64, error) { return 4 << 30, nil })
		}
		_, err := New(s.options())
		if err == nil || !strings.Contains(err.Error(), "less than the least cache") {
			t.Fatalf("a start with a fifth of 4 GiB, less than 1 GiB, got %v", err)
		}
	})
}

func TestDownloadsGoPastTheLimitAndEvictionComesBackToIt(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = 2 * mib }

		const file = 128*kib + 4*kib
		f, content := s.files(30, 128*kib)
		s.start()
		start := time.Now()
		for i := range f {
			if got := s.readClosed(f[i]); !bytes.Equal(got, content[i]) {
				t.Fatalf("f%d reads different", i)
			}
		}
		if took := time.Since(start); took > time.Second {
			t.Fatalf("thirty reads into a cache for fifteen took %v: a download waited for room", took)
		}

		if n := s.du(); n <= 2*mib {
			t.Fatalf("right after the reads the cache takes %d bytes, within its limit: the limit is not soft", n)
		}
		time.Sleep(5 * time.Second)
		if n := s.du(); n <= 2*mib {
			t.Fatalf("an eviction ran %d s after the one before", 5)
		}
		time.Sleep(evictionTime)

		if n := s.du(); n > 2*mib || n <= 2*mib-file {
			t.Fatalf("after the eviction the cache takes %d bytes, want just within 2 MiB", n)
		}
	})
}

func TestOpenFilesAreNeitherEvictedNorCounted(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		f, _ := s.files(4, 400*kib)
		s.start()
		s.mustRead(s.open(f[0]), f[0], 0, 400*kib)
		s.readClosed(f[1])
		s.readClosed(f[2])
		time.Sleep(evictionTime)

		for i := range 3 {
			if s.cached(f[i]) != 400*kib {
				t.Fatalf("f%d was evicted with the closed files within the limit", i)
			}
		}
		s.readClosed(f[3])
		time.Sleep(evictionTime)
		if s.cached(f[0]) != 400*kib || s.cached(f[1]) != 0 {
			t.Fatalf("the open f0 has %d bytes cached, the closed f1 %d", s.cached(f[0]), s.cached(f[1]))
		}
	})
}

func TestAnOpenFileLargerThanTheCacheReadsThroughAndStays(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		f, content := s.files(1, 4*mib)
		s.start()
		r, err := s.cache.Open(f[0])
		if err != nil {
			t.Fatal(err)
		}
		var got []byte
		for off := int64(0); off < 4*mib; off += 64 * kib {
			got = append(got, s.mustRead(r, f[0], off, 64*kib)...)
			time.Sleep(time.Second)
		}
		if !bytes.Equal(got, content[0]) {
			t.Fatal("the file read through the cache differs")
		}
		time.Sleep(evictionTime)
		if s.cached(f[0]) != 4*mib {
			t.Fatalf("the open file has %d bytes cached of the 4 MiB read", s.cached(f[0]))
		}
		r.Close()
		time.Sleep(evictionTime)

		if n := s.cached(f[0]); n == 0 || s.du() > mib {
			t.Fatalf("closed, the file larger than the cache has %d bytes cached and the cache takes %d", n, s.du())
		}
	})
}

func TestReadsFromAGoingDownloadCountForThePiece(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }
		f, content := s.files(3, 400*kib)
		s.start()
		slow := func(ino stored.Ino) {
			if ino == f[1].Ino {
				time.Sleep(3 * time.Second)
			}
		}
		setHook(s.cache, atOnly(stepCheckDone, slow))
		s.emu.SetMediaDelay(2 * time.Second)
		var readers sync.WaitGroup
		for range 3 {
			readers.Go(func() {
				r, err := s.cache.Open(f[0])
				if err != nil {
					t.Error(err)
					return
				}

				defer r.Close()
				if got, err := s.readAt(r, f[0], 0, 400*kib); err != nil || !bytes.Equal(got, content[0]) {
					t.Errorf("f0 reads different from a download that is going: %v", err)
				}
			})
		}
		readers.Wait()
		waitUntil(t, func() bool { return s.cached(f[0]) == 400*kib })
		s.emu.SetMediaDelay(0)
		for range 2 {
			s.readClosed(f[1])
		}

		s.waitChecks(f[0], f[1])
		for range 4 {
			s.readClosed(f[2])
		}
		time.Sleep(evictionTime)
		if s.cached(f[0]) != 400*kib || s.cached(f[1]) != 0 {
			t.Fatalf("f0, read by three at once as it came, has %d bytes cached, f1, read twice, %d", s.cached(f[0]),
				s.cached(f[1]))
		}
	})
}

func (s *stand) waitChecks(files ...File) {
	s.t.Helper()
	for _, f := range files {
		if err := s.cache.Check(s.t.Context(), f); err != nil {
			s.t.Fatal(err)
		}
	}
}
