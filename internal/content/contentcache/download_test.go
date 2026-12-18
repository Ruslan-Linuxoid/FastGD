package contentcache

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestCachedPiecesSurviveRestartWithDriveDown(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		content := randomBytes(4*mib, 8)
		cached := s.put("cached.bin", content)
		cold := s.put("cold.bin", []byte("never read"))
		s.start()
		s.mustRead(s.open(cached), cached, 0, len(content))
		s.settled(1)

		s.restart()
		s.emu.SetOffline(true)
		if got := s.mustRead(s.open(cached), cached, 0, len(content)); !bytes.Equal(got, content) {
			t.Fatal("cached content differs after restart")
		}
		if _, err := s.readAt(s.open(cold), cold, 0, 10); err == nil || errors.Is(err, context.Canceled) {
			t.Fatal("a file never read reads without the network")
		}
	})
}

func TestCutDownloadResumesWhereItBroke(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {

		content := randomBytes(mib, 9)
		f := s.put("f.bin", content)
		s.start()
		r := s.open(f)

		s.emu.ResetRequests()
		s.emu.Media.CutMedia(1, 100*kib)
		if got := s.mustRead(r, f, 0, mib); !bytes.Equal(got, content[:mib]) {
			t.Fatal("bytes differ from Drive's")
		}
		if got := s.mediaRanges(); !slices.Contains(got, rangeHeader(100*kib, mib)) {
			t.Fatalf("downloads %q, want the rest from %d after the cut", got, 100*kib)
		}
		s.settled(2)
		s.emu.SetOffline(true)
		if got := s.mustRead(s.open(f), f, 0, mib); !bytes.Equal(got, content[:mib]) {
			t.Fatal("the cached piece differs from Drive's")
		}
	})
}

func TestBrokenDownloadIsNeverCached(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		f := s.put("f.bin", randomBytes(mib, 10))
		s.start()
		r := s.open(f)
		s.emu.Media.CutMedia(-1, 1000)
		if _, err := s.readAt(r, f, 0, 64*kib); err == nil || errors.Is(err, context.Canceled) {
			t.Fatal("a read of a broken download went through")
		}
		if ps := s.pieces(f); len(ps) != 0 {
			t.Fatalf("broken downloads were recorded: %v", ps)
		}
		s.emu.Media.CutMedia(0, 0)
		s.emu.SetOffline(true)
		s.restart()
		if _, err := s.readAt(s.open(f), f, 0, 64*kib); err == nil || errors.Is(err, context.Canceled) {
			t.Fatal("after a restart without the network a broken download reads")
		}
	})
}

func TestFailedPrefetchGoesAgain(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		f := s.put("f.bin", randomBytes(4*mib, 95))
		s.start()
		r := s.open(f)

		s.mustRead(r, f, 0, 16*kib)
		s.mustRead(r, f, 16*kib, 16*kib)
		waitUntil(t, func() bool { return s.holds(f, 0, 48*kib) })

		s.emu.Limits.FailRequests(1<<20, 503, "backendError", 0)
		s.mustRead(r, f, 32*kib, 16*kib)
		time.Sleep(5 * time.Second)
		if s.holds(f, 48*kib, 64*kib) {
			t.Fatal("scenario not built: the prefetch came while Drive failed")
		}
		s.emu.Limits.FailRequests(0, 0, "", 0)
		time.Sleep(10 * time.Second)
		if !s.holds(f, 48*kib, 64*kib) {
			t.Fatalf("the prefetch Drive failed did not go again: %v", s.pieces(f))
		}
	})
}
