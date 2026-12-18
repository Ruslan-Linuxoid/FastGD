package upload_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestTypeOfAFileRenamedBeforeItsUploadIsOneInDriveAndHere(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		ino := s.writeFile("", "a.txt", []byte("text")).Ino
		s.rename("a.txt", "a.bin")
		s.uploadAll()
		if here, there := s.row(ino).Mime, s.inDrive("a.bin").MimeType; here != there ||
			here != "application/octet-stream" {
			t.Fatalf("the database has the type %q, Drive %q, want that of a.bin in both", here, there)
		}
	})
}

func (s *stand) later() {
	s.clock.Advance(20 * time.Minute)
	s.round()
}

func TestDamagedUploadsCountOnlyInARow(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		ino := s.writeFile("", "f.bin", testenv.RandomBytes(5000, 31)).Ino
		s.emu.Uploads.CorruptUploads(2)
		s.later()
		s.later()
		s.emu.SetOffline(true)
		s.later()
		s.emu.SetOffline(false)
		s.emu.Uploads.CorruptUploads(2)
		s.later()
		s.later()
		if it := s.tried(ino); !it.Dirty || it.Attempts != 5 {
			t.Fatalf("scenario not built: the file is dirty %v after %d tries", it.Dirty, it.Attempts)
		}
		if lines := s.logs("upload keeps arriving damaged"); len(lines) != 0 {
			t.Fatalf("four damaged uploads with another failure in the middle are logged as a row: %q", lines)
		}
		s.emu.Uploads.CorruptUploads(1)
		s.later()
		if lines := s.logs("upload keeps arriving damaged"); len(lines) != 1 {
			t.Fatalf("three damaged uploads in a row gave %d lines in the log", len(lines))
		}
	})
}

func (s *stand) requireUploadedClean(ino stored.Ino, step string) {
	s.t.Helper()
	if it := s.tried(ino); it.Dirty || it.LastError != "" {
		s.t.Fatalf("after %s the file is dirty %v with the error %q", step, it.Dirty, it.LastError)
	}
}

func TestUploadAnswerWithoutMD5AsksDriveForIt(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.Uploads.LeaveMD5OutOfUploadAnswers(true)
		s.smallSessions()
		s.start()

		content := testenv.RandomBytes(5000, 560)
		ino := s.writeFile("", "f.bin", content).Ino
		s.emu.ResetRequests()
		s.later()
		s.requireUploadedClean(ino, "the upload")
		if sent, _ := s.uploads(); sent != 1 {
			t.Fatalf("the content went to Drive %d times, want once", sent)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("Drive holds other content")
		}

		w := s.writer(s.row(ino))
		w.write(100, []byte("changed"))
		w.close()
		copy(content[100:], "changed")
		s.emu.ResetRequests()
		s.later()
		s.requireUploadedClean(ino, "the update")
		if sent, _ := s.uploads(); sent != 1 {
			t.Fatalf("the new content went to Drive %d times, want once", sent)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("Drive holds other content after the update")
		}

		big := s.writeFile("", "big.bin", testenv.RandomBytes(sessionFrom, 561)).Ino
		s.emu.ResetRequests()
		s.later()
		s.requireUploadedClean(big, "the session")
		if u := s.uploadsSeen(); u.simple != 0 || u.sessions != 1 {
			t.Fatalf("the file of 100 MiB went up as %+v, want one session", u)
		}
	})
}
