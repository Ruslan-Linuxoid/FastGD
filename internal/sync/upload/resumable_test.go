package upload_test

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestChunksFollowTheUploadSpeed(t *testing.T) {

	onStand(t, func(t *testing.T, s *stand) {
		s.transferTime = time.Second
		read := testenv.RandomBytes(4<<20, 58)
		s.fromDrive("read.bin", read)
		s.smallSessions()
		s.start()

		s.emu.Media.SetMediaRate(64 << 20)
		if !bytes.Equal(s.read("read.bin"), read) {
			t.Fatal("scenario not built: the file read from Drive is other")
		}

		s.emu.SetUploadPace(0, 38<<20/10)
		content := testenv.RandomBytes(sessionFrom+8<<20, 52)
		s.writeFile("", "f.bin", content)
		requireGrown(t, s.chunksUpTo(5<<20), len(content), "at 3.8 MiB/s")
		s.emu.SetUploadPace(0, 0)
		s.uploadAll()
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func requireGrown(t *testing.T, sizes []int64, size int, at string) {
	t.Helper()
	if len(sizes) < 3 || sizes[0] != 1<<20 {
		t.Fatalf("chunks of %v, want the first at 1 MiB before any measurement", sizes)
	}
	tail, off, grown := int64(size-1)/(256<<10)*(256<<10), sizes[0], 0
	for _, n := range sizes[1:] {
		if off += n; off >= tail {
			break
		}
		if grown++; n != 2<<20 {
			t.Fatalf("chunks of %v %s, want 2 MiB after the first", sizes, at)
		}
	}
	if grown < 2 {
		t.Fatalf("chunks of %v: fewer than two before the tail", sizes)
	}
}

func TestChunksAddTheUploadLatency(t *testing.T) {

	onStand(t, func(t *testing.T, s *stand) {
		s.transferTime = 250 * time.Millisecond
		s.smallSessions()
		s.start()

		s.emu.SetUploadPace(250*time.Millisecond, 6<<20)
		content := testenv.RandomBytes(sessionFrom+8<<20, 59)
		s.writeFile("", "f.bin", content)
		requireGrown(t, s.chunksUpTo(5<<20), len(content), "at 6 MiB/s and a latency of 250 ms")
		s.emu.SetUploadPace(0, 0)
		s.uploadAll()
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestCutChunkGoesOnFromWhatDriveHas(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		s.start()
		content := testenv.RandomBytes(sessionFrom+6<<20, 53)
		s.writeFile("", "f.bin", content)
		s.emu.Sessions.CutUploads(1, 300<<10)
		s.uploadAll()
		u := s.uploadsSeen()

		if u.sessions != 1 || u.status == 0 || !slices.Contains(u.chunks, 256<<10) {
			t.Fatalf("after a cut at 300 KiB the upload went as %+v", u)
		}

		for i, from := range u.chunks {
			if end := from + u.sizes[i]; end != int64(len(content)) && end%(256<<10) != 0 {
				t.Fatalf("the chunk at %d ends at %d, not at a multiple of 256 KiB: %+v", from, end, u)
			}
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestSessionDriveRefusesForGoodStartsAgain(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		hook := s.chunkHook()
		s.start()
		content := testenv.RandomBytes(sessionFrom+6<<20, 71)
		it := s.writeFile("", "f.bin", content)
		refused := false
		*hook = func(off int64) {
			if off > 0 && !refused {
				refused = true
				s.emu.Limits.FailRequests(1, 400, "badRequest", 0)
			}
		}
		s.clock.Advance(20 * time.Minute)
		s.round()
		if !refused {
			t.Fatal("scenario not built: no second chunk")
		}
		if u := s.uploadsSeen(); u.sessions != 1 || u.status != 0 {
			t.Fatalf("after the refusal the round went on as %+v, want it to end there", u)
		}
		if ses, err := s.store.Local().UploadSession(it.Ino); err != nil || ses.Address != "" {
			t.Fatalf("the refused session is kept: %+v, %v", ses, err)
		}
		s.uploadAll()
		if u := s.uploadsSeen(); u.sessions != 2 {
			t.Fatalf("the upload went on as %+v, want a second session", u)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestRateLimitOnAChunkKeepsTheSession(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		hook := s.chunkHook()
		s.start()
		content := testenv.RandomBytes(sessionFrom+6<<20, 72)
		s.writeFile("", "f.bin", content)
		limited := false
		*hook = func(off int64) {
			if off > 0 && !limited {
				limited = true
				s.emu.Limits.FailRequests(1, 429, "rateLimitExceeded", 0)
			}
		}
		s.uploadAll()
		if u := s.uploadsSeen(); !limited || u.sessions != 1 {
			t.Fatalf("after a rate limit on a chunk the upload went as %+v, want one session", u)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}
