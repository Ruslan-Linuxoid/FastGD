package contentcache

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
)

func TestReadAnyOffsetWithRangeRequests(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		content := randomBytes(3<<20+17, 1)
		f := s.put("f.bin", content)
		s.start()
		r := s.open(f)
		s.emu.ResetRequests()
		for _, off := range []int64{0, 1<<20 + 3, int64(len(content)) - 100} {
			want := content[off:min(off+4096, int64(len(content)))]
			if got := s.mustRead(r, f, off, 4096); !bytes.Equal(got, want) {
				t.Fatalf("read at %d: %d bytes, not the file's", off, len(got))
			}
		}
		if got, err := s.readAt(r, f, int64(len(content)), 10); len(got) != 0 || err != nil {
			t.Fatalf("read at EOF = %d, %v", len(got), err)
		}
		var asked int64
		for _, size := range s.requestSizes() {
			asked += size
		}
		if asked == 0 || asked >= int64(len(content))/4 {
			t.Fatalf("three reads of 4 KiB downloaded %d bytes", asked)
		}
	})
}

func TestCutDownloadIsAnErrorNotAShortRead(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		f := s.put("f", randomBytes(1<<20, 2))
		s.start()
		r := s.open(f)
		s.emu.Media.CutMedia(-1, 1000)
		got, err := s.readAt(r, f, 0, 64<<10)
		if len(got) != 0 || err == nil || errors.Is(err, context.Canceled) {
			t.Fatalf("read over a cut connection gave %d bytes, %v; want none and an error", len(got), err)
		}
	})
}

func TestSequentialReadStaysUnderTheCap(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = 8 * mib }
		f := s.put("video.bin", randomBytes(4*mib, 15))
		s.start()
		r := s.open(f)
		s.emu.ResetRequests()
		for off := int64(0); off < f.Size; off += 64 * kib {
			s.mustRead(r, f, off, 64*kib)
		}
		want := []int64{64 * kib, 64 * kib, 64 * kib, 256 * kib, 576 * kib, mib, mib, mib}
		if got := s.requestSizes(); !slices.Equal(got, want) {
			t.Fatalf("under a 1 MiB cap the requests are %v, want %v", got, want)
		}
	})
}

func TestWindowCapFollowsTheNetwork(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		f := s.put("f.bin", randomBytes(4*mib, 6))
		s.start()
		if c := s.cache.WindowCap(); c != mib {
			t.Fatalf("before any measurement the cap is %d, want 1 MiB", c)
		}

		s.emu.Media.SetMediaRate(512 * kib)
		r := s.open(f)
		s.mustRead(r, f, 0, 4*kib)
		s.mustRead(r, f, mib, 256*kib)
		s.mustRead(r, f, 2*mib, 256*kib)
		if c := s.cache.WindowCap(); c != 4*mib {
			t.Fatalf("at 512 KiB/s the cap is %d, want 4 MiB", c)
		}
	})
}

func TestWindowCapFollowsTheLinkTwoDownloadsShare(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		a, b := s.put("a.bin", randomBytes(4*mib, 19)), s.put("b.bin", randomBytes(4*mib, 20))
		s.start()
		s.emu.Media.SetMediaRate(512 * kib)
		read := make(chan error)
		for _, f := range []File{a, b} {
			r := s.open(f)
			go func() {
				_, err := s.readAt(r, f, mib, 256*kib)
				if err == nil {
					_, err = s.readAt(r, f, 2*mib, 256*kib)
				}
				read <- err
			}()
		}
		for range 2 {
			if err := <-read; err != nil {
				t.Fatal(err)
			}
		}
		if c := s.cache.WindowCap(); c != 4*mib {
			t.Fatalf("two downloads sharing 512 KiB/s give a cap of %d, want 4 MiB", c)
		}
	})
}

func TestWindowIsDividedAmongTheFilesDownloadedAtOnce(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {

		limits := drivelink.DefaultLimits()
		limits.IdleRead, limits.PerSecond = time.Minute, 1e6
		cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator", Limits: limits,
			HTTPClient: &http.Client{Transport: inprocess.Transport(s.emu)}})
		if err != nil {
			t.Fatal(err)
		}
		s.drive = cl
		files := []File{s.put("a.bin", randomBytes(4*mib, 30)), s.put("b.bin", randomBytes(4*mib, 31)),
			s.put("c.bin", randomBytes(4*mib, 32))}
		s.start()

		s.emu.Media.SetMediaRate(512 * kib)
		a := files[0]
		r := s.open(a)
		s.mustRead(r, a, 0, 4*kib)
		s.mustRead(r, a, mib, 256*kib)
		s.mustRead(r, a, 2*mib, 256*kib)
		s.atRest()
		whole := s.cache.WindowCap()
		if whole != 4*mib || s.cache.dl.windowCapOf(a.Ino) != whole {
			t.Fatalf("a file read alone has a window of %d, the cap is %d, want 4 MiB for both",
				s.cache.dl.windowCapOf(a.Ino), whole)
		}

		s.emu.StallMedia(1000)
		ctx, cancel := context.WithCancel(context.Background())
		read := make(chan struct{})
		for _, f := range files {
			r := s.open(f)
			go func() {
				_, _ = r.ReadAt(ctx, f, make([]byte, 256*kib), 3*mib)
				read <- struct{}{}
			}()
		}
		third := whole / 3 / 4096 * 4096
		windows := func() []int64 {
			out := make([]int64, 0, len(files))
			for _, f := range files {
				out = append(out, s.cache.dl.windowCapOf(f.Ino))
			}
			return out
		}
		waitUntil(t, func() bool { return slices.Equal(windows(), []int64{third, third, third}) })

		cancel()
		for range files {
			<-read
		}
	})
}

func TestWindowCapIsAShareOfTheCache(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = 16 * mib }
		f := s.put("f.bin", randomBytes(4*mib, 7))
		s.start()
		s.emu.Media.SetMediaRate(512 * kib)
		r := s.open(f)
		s.mustRead(r, f, mib, 256*kib)
		s.mustRead(r, f, 2*mib, 256*kib)
		if c := s.cache.WindowCap(); c != 2*mib {
			t.Fatalf("with a 16 MiB cache the cap is %d, want an eighth, 2 MiB", c)
		}
	})
}
