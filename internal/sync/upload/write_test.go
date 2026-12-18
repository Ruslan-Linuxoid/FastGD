package upload_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (s *stand) uploads() (content, metadata int) {
	for _, r := range s.emu.Requests() {
		switch {
		case strings.HasPrefix(r.Path, "/upload/"):
			content++
		case r.Method == http.MethodPatch || (r.Method == http.MethodPost && r.Path == "/drive/v3/files"):
			metadata++
		}
	}
	return content, metadata
}

func TestEmptyFileWithAnOpenWriterWaitsTenMinutes(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.emu.ResetRequests()
		w := s.create("", "empty.txt")
		s.clock.Advance(10*time.Minute - time.Second)
		s.round()
		if got := s.emu.Requests(); len(got) != 0 {
			t.Fatalf("Drive got %d requests for an empty open file within ten minutes, the first %+v", len(got), got[0])
		}
		s.clock.Advance(2 * time.Second)
		s.round()
		if f := s.inDrive("empty.txt"); len(f.Content) != 0 {
			t.Fatalf("the empty file went up with %d bytes", len(f.Content))
		}
		w.close()

		w = s.create("", "late.txt")
		s.clock.Advance(8 * time.Minute)
		w.write(0, []byte("late"))
		s.clock.Advance(12 * time.Hour)
		s.round()
		if n := len(s.emu.Children(s.emu.Root())); n != 1 {
			t.Fatalf("Drive holds %d items: the file written late went before it was flushed", n)
		}
		w.fsync()
		s.round()
		if f := s.inDrive("late.txt"); string(f.Content) != "late" {
			t.Fatalf("the file written late went up with %q", f.Content)
		}
		w.close()

		s.create("", "closed-empty.txt").close()
		s.round()
		s.inDrive("closed-empty.txt")
	})
}

func TestAnEmptyFileOpenedAgainWaitsForItsFirstWrite(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		w := s.create("", "again.txt")
		w.close()
		s.clock.Advance(11 * time.Minute)
		w = s.writer(s.row(w.ino))
		s.clock.Advance(time.Minute)
		s.round()
		if n := len(s.emu.Children(s.emu.Root())); n != 0 {
			t.Fatal("an empty file opened again went up before its first write")
		}
		w.write(0, []byte("now"))
		w.close()
		s.uploadAll()
		if f := s.inDrive("again.txt"); string(f.Content) != "now" {
			t.Fatalf("Drive has %q", f.Content)
		}
	})
}

func TestRepeatedClosesWithinTwoSecondsAreOneUpload(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()

		s.writeFile("", "f.txt", []byte("one"))
		s.rewrite("f.txt", []byte("two"))
		s.round()
		if c, _ := s.uploads(); c != 1 || string(s.inDrive("f.txt").Content) != "two" {
			t.Fatalf("%d uploads, Drive holds %q", c, s.inDrive("f.txt").Content)
		}
		s.emu.ResetRequests()
		s.clock.Advance(time.Second)
		s.rewrite("f.txt", []byte("three"))
		s.round()
		s.clock.Advance(900 * time.Millisecond)
		s.rewrite("f.txt", []byte("four"))
		s.round()
		if c, _ := s.uploads(); c != 0 {
			t.Fatalf("%d uploads within two seconds of the one before", c)
		}
		s.clock.Advance(200 * time.Millisecond)
		s.round()
		if c, _ := s.uploads(); c != 1 || string(s.inDrive("f.txt").Content) != "four" {
			t.Fatalf("%d uploads after the two seconds, Drive holds %q", c, s.inDrive("f.txt").Content)
		}
	})
}

func (s *stand) requireSameContentKeptHere(ino stored.Ino, firstModified, written time.Time, content []byte) {
	s.t.Helper()
	id := s.row(ino).ID

	if c, m := s.uploads(); c != 0 || m != 1 {
		s.t.Fatalf("the same content took %d uploads of content and %d requests of metadata, want 0 and 1", c, m)
	}
	if it := s.row(ino); it.AheadOfDrive() {
		s.t.Fatalf("the file with the content Drive holds still waits for Drive: %+v", it)
	}
	if f, _ := s.emu.Get(id); !f.Modified.Equal(written) || !written.After(firstModified) ||
		len(s.emu.Revisions(id)) != 1 {
		s.t.Fatalf("Drive holds the time %v in %d revisions, want the time of the write, %v, in one", f.Modified,
			len(s.emu.Revisions(id)), written)
	}
	if mtime := s.mtime(ino); !mtime.Equal(written) {
		s.t.Fatalf("the mount shows the time %v, the file was written at %v", mtime, written)
	}
	if got := s.read("f.bin"); !bytes.Equal(got, content) {
		s.t.Fatal("the file reads different")
	}
}

func (s *stand) requireOtherContentGoesUp(id string) []byte {
	s.t.Helper()
	other := testenv.RandomBytes(300000, 32)
	s.rewrite("f.bin", other)
	s.round()
	if f, _ := s.emu.Get(id); !bytes.Equal(f.Content, other) || len(s.emu.Revisions(id)) != 2 {
		s.t.Fatalf("other content: Drive holds %d revisions", len(s.emu.Revisions(id)))
	}
	return other
}

func (s *stand) requireSameContentWaitsTenMinutes(ino stored.Ino, other []byte) {
	s.t.Helper()
	id := s.row(ino).ID
	s.clock.Advance(10*time.Minute - time.Second)
	s.rewrite("f.bin", other)
	s.round()
	if got := len(s.emu.Revisions(id)); got != 2 || s.row(ino).AheadOfDrive() {
		s.t.Fatalf("the same content just within ten minutes: %d revisions, want 2", got)
	}
	s.emu.ResetRequests()
	s.clock.Advance(2 * time.Second)
	s.rewrite("f.bin", other)
	s.round()
	if c, _ := s.uploads(); c != 1 || s.row(ino).AheadOfDrive() {
		s.t.Fatalf("the same content after ten minutes: %d uploads, want 1", c)
	}
}

func TestSameContentIsNotUploadedAgainWithinTenMinutes(t *testing.T) {
	t.Parallel()
	onStand(t, func(_ *testing.T, s *stand) {
		s.start()
		content := testenv.RandomBytes(300000, 31)
		ino := s.writeFile("", "f.bin", content).Ino
		s.round()
		id := s.row(ino).ID
		first, _ := s.emu.Get(id)
		s.emu.ResetRequests()
		s.clock.Advance(5 * time.Minute)
		s.rewrite("f.bin", content)
		written := s.mtime(ino)
		s.round()
		s.requireSameContentKeptHere(ino, first.Modified, written, content)
		other := s.requireOtherContentGoesUp(id)
		s.requireSameContentWaitsTenMinutes(ino, other)
	})
}

func TestDamagedUploadIsRetried(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		content := testenv.RandomBytes(100000, 30)
		ino := s.writeFile("", "f.bin", content).Ino
		s.emu.Uploads.CorruptUploads(1)
		s.clock.Advance(time.Minute)
		s.round()
		if it := s.tried(ino); !it.Dirty || it.Attempts != 1 {
			t.Fatalf("after a damaged upload: dirty %v, attempts %d", it.Dirty, it.Attempts)
		}
		s.uploadAll()
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("Drive kept the damaged content")
		}
		if it := s.row(ino); it.Dirty || it.MD5 != md5Hex(content) {
			t.Fatalf("after the retry: %+v", it)
		}
	})
}

func TestWriteDuringUploadIsNotLost(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		ino := s.writeFile("", "f.bin", []byte("first part, ")).Ino
		s.clock.Advance(time.Minute)
		release := s.emu.HoldUploads()
		done := make(chan struct{})
		go func() {
			s.round()
			close(done)
		}()
		testenv.WaitUntil(t, func() bool { return s.emu.UploadsWaiting() == 1 })

		w := s.writer(s.row(ino))
		w.write(12, []byte("second part"))
		w.close()
		release()
		<-done
		if !s.row(ino).Dirty {
			t.Fatal("the file is clean although written during its upload")
		}
		s.uploadAll()
		if f := s.inDrive("f.bin"); string(f.Content) != "first part, second part" {
			t.Fatalf("Drive has %q", f.Content)
		}
	})
}
