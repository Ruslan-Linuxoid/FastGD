//go:build testhooks

package upload_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAppendsDuringTheUploadOfTheVersionBefore(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {

		s.smallSessions()
		content := s.startWith(sessionFrom+6<<20, 99)
		s.emu.SetUploadPace(0, 8<<20)
		w := s.writer(s.item("f.bin"))
		want := append([]byte(nil), content...)
		more := testenv.RandomBytes(256<<10, 100)
		w.write(int64(len(want)), more)
		want = append(want, more...)
		w.close()
		s.clock.Advance(20 * time.Minute)
		done := make(chan struct{})
		go func() {
			s.round()
			close(done)
		}()

		testenv.WaitUntil(t, func() bool { return s.emu.SessionBytes() > 0 })
		w = s.writer(s.item("f.bin"))
		for i := range 4 {
			chunk := testenv.RandomBytes(300<<10, uint64(101+i))
			w.write(int64(len(want)), chunk)
			want = append(want, chunk...)
		}
		select {
		case <-done:
			t.Fatal("the upload of the version before ended before the appends")
		default:
		}
		w.close()
		s.emu.SetUploadPace(0, 0)
		<-done
		s.uploadAll()
		if f := s.inDrive("f.bin"); !bytes.Equal(f.Content, want) {
			t.Fatalf("Drive holds %d bytes, want the whole %d", len(f.Content), len(want))
		}
	})
}

func requireRecordedLater(t *testing.T, writeAfter bool) {
	t.Helper()
	onStand(t, func(t *testing.T, s *stand) {
		content := s.startWith(3<<20, 79)
		ino := s.item("f.bin").Ino
		w := s.writer(s.row(ino))
		w.write(1<<20, []byte("edit"))

		w.fsync()
		copy(content[1<<20:], "edit")
		fails := 1
		s.edits.BeforeRecord(func() error {
			if fails > 0 {
				fails--
				return errors.New("the database is busy")
			}
			return nil
		})
		s.later()
		if it := s.tried(ino); !it.Dirty || !strings.Contains(it.LastError, "the database is busy") {
			t.Fatalf("after the record failed the file is dirty %v with the error %q", it.Dirty, it.LastError)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("scenario not built: Drive did not take the upload")
		}
		if writeAfter {
			w.write(2<<20, []byte("more"))
			copy(content[2<<20:], "more")
		}
		w.close()
		s.uploadAll()
		s.requireRecordedAfterUpload(ino, content, writeAfter)
	})
}

func (s *stand) requireRecordedAfterUpload(ino stored.Ino, content []byte, writeAfter bool) {
	s.t.Helper()
	it := s.tried(ino)
	if it.Dirty || it.LastError != "" || it.Base != 0 {
		s.t.Fatalf("the file is dirty %v, base %d, error %q", it.Dirty, it.Base, it.LastError)
	}
	if !bytes.Equal(s.inDrive("f.bin").Content, content) || it.MD5 != md5Hex(content) {
		s.t.Fatal("Drive and the database hold other content")
	}
	want := 1
	if writeAfter {
		want = 2
	}
	if u := s.uploadsSeen(); u.simple != want {
		s.t.Fatalf("the content went up %d times, want %d", u.simple, want)
	}
}

func TestUploadTheDatabaseDidNotRecordIsRecordedLater(t *testing.T) {
	t.Parallel()
	for name, writeAfter := range map[string]bool{"no write since": false, "written since": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			requireRecordedLater(t, writeAfter)
		})
	}
}
