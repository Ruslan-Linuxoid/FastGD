package upload_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestStoppedUploadGoesOnAfterRestart(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		content := testenv.RandomBytes(sessionFrom+8<<20, 54)
		s.upToFirstChunk(content)

		s.restart()
		held := s.emu.SessionBytes()
		s.emu.ResetRequests()
		s.uploadAll()
		u := s.uploadsSeen()
		if u.sessions != 0 || u.status == 0 || len(u.chunks) == 0 || u.chunks[0] != held {
			t.Fatalf("after the restart the upload went as %+v, want the session to go on from %d", u, held)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestLostLastAnswerCompletesFromTheStatus(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		s.start()
		content := testenv.RandomBytes(sessionFrom+6<<20, 60)
		s.writeFile("", "f.bin", content)
		s.emu.Uploads.LoseUploadAnswers(1)
		s.uploadAll()
		u := s.uploadsSeen()
		if u.sessions != 1 || u.status == 0 {
			t.Fatalf("after a lost answer the upload went as %+v", u)
		}
		seen := map[int64]bool{}
		for _, off := range u.chunks {
			if seen[off] {
				t.Fatalf("the chunk at %d went twice: %+v", off, u)
			}
			seen[off] = true
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestSessionGoneMidwayUploadsAgain(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		s.start()
		content := testenv.RandomBytes(sessionFrom+8<<20, 61)
		s.emu.SetUploadPace(0, 4<<20)
		it := s.writeFile("", "f.bin", content)
		s.clock.Advance(20 * time.Minute)
		done := make(chan struct{})
		go func() {
			s.round()
			close(done)
		}()
		testenv.WaitUntil(t, func() bool { return s.emu.SessionBytes() >= 1<<20 })
		s.emu.Sessions.ExpireUploadSessions()
		s.emu.SetUploadPace(0, 0)
		<-done

		if u := s.uploadsSeen(); u.sessions != 2 {
			t.Fatalf("after the session was gone the upload went as %+v, want a second session", u)
		}
		if it := s.tried(it.Ino); it.Dirty || it.Attempts != 0 || it.LastError != "" {
			t.Fatalf("after the round the file is dirty %v, with %d failed tries and the error %q", it.Dirty, it.Attempts,
				it.LastError)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestUploadGivesUpForTheRoundWhenDriveTakesNoByte(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		s.start()
		content := testenv.RandomBytes(sessionFrom+2<<20, 62)
		it := s.writeFile("", "f.bin", content)
		s.emu.Sessions.CutUploads(-1, 0)
		s.clock.Advance(20 * time.Minute)
		s.round()
		if it := s.tried(it.Ino); !it.Dirty || !strings.Contains(it.LastError, "took no byte of 3 chunks in a row") {
			t.Fatalf("the file is dirty %v with the error %q", it.Dirty, it.LastError)
		}
		if u := s.uploadsSeen(); len(u.chunks) != 3 {
			t.Fatalf("the round sent %d chunks, want 3: %+v", len(u.chunks), u)
		}
		ses, err := s.store.Local().UploadSession(it.Ino)
		if err != nil || ses.Address == "" {
			t.Fatalf("the session is not kept for the next round: %v", err)
		}
		s.emu.Sessions.CutUploads(0, 0)
		s.emu.ResetRequests()
		s.uploadAll()
		if u := s.uploadsSeen(); u.sessions != 0 {
			t.Fatalf("the next round opened %d sessions, want the kept one to go on", u.sessions)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestExpiredSessionUploadsAgain(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		content := testenv.RandomBytes(sessionFrom+8<<20, 56)
		s.upToFirstChunk(content)

		s.restart()
		s.emu.Sessions.ExpireUploadSessions()
		s.emu.ResetRequests()
		s.uploadAll()
		if u := s.uploadsSeen(); u.sessions != 1 || !slices.Contains(u.chunks, 0) {
			t.Fatalf("after the session expired the upload went as %+v, want a new session", u)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}
	})
}

func TestChangedBigFileGoesUpInASession(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		s.start()
		content := testenv.RandomBytes(sessionFrom+7<<20, 57)
		it := s.writeFile("", "f.bin", content)
		s.uploadAll()
		s.emu.ResetRequests()

		w := s.writer(s.row(it.Ino))
		w.truncate(sessionFrom + 6<<20)
		w.close()
		s.uploadAll()
		if u := s.uploadsSeen(); u.sessions != 1 {
			t.Fatalf("the new content went up as %+v, want one session", u)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content[:sessionFrom+6<<20]) {
			t.Fatal("the new content went up different")
		}
	})
}
