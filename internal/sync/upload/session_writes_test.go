package upload_test

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestWriteAfterTheSessionStartedUploadsAgain(t *testing.T) {
	t.Parallel()
	for _, restartFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart first %v", restartFirst), func(t *testing.T) {
			t.Parallel()
			onStand(t, func(t *testing.T, s *stand) {
				s.smallSessions()
				content := testenv.RandomBytes(sessionFrom+8<<20, 55)
				s.upToFirstChunk(content)
				if restartFirst {
					s.restart()
				}

				w := s.writer(s.item("f.bin"))
				w.write(0, []byte("changed"))
				w.close()
				copy(content, "changed")
				ses, err := s.store.Local().UploadSession(s.item("f.bin").Ino)
				if err != nil || ses.Address != "" {
					t.Fatalf("after a write the session is %q (%v)", ses.Address, err)
				}

				s.restart()
				s.emu.ResetRequests()
				s.uploadAll()
				if u := s.uploadsSeen(); u.sessions != 1 || !slices.Contains(u.chunks, 0) {
					t.Fatalf("after a write the upload went as %+v, want a new session from the start", u)
				}
				if !bytes.Equal(s.inDrive("f.bin").Content, content) {
					t.Fatal("the file went up different")
				}
			})
		})
	}
}

func TestRenameDuringASessionReachesDrive(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		content := testenv.RandomBytes(sessionFrom+8<<20, 59)
		s.upToFirstChunk(content)
		s.rename("f.bin", "g.bin")
		s.restart()
		s.uploadAll()
		if !bytes.Equal(s.inDrive("g.bin").Content, content) {
			t.Fatal("the renamed file went up different")
		}
		if n := len(s.emu.Children(s.emu.Root())); n != 1 {
			t.Fatalf("Drive holds %d items after the rename, want 1", n)
		}
	})
}

func TestWriteDuringTheLastChunkNeverMixesVersions(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.smallSessions()
		hook := s.chunkHook()
		s.start()
		const size = sessionFrom + 100<<10
		content := testenv.RandomBytes(size, 90)
		it := s.writeFile("", "f.bin", content)
		patch := testenv.RandomBytes(64<<10, 91)
		wrote := false
		*hook = func(from int64) {

			if wrote || from < size-100<<10 {
				return
			}
			wrote = true
			w := s.writer(s.row(it.Ino))
			w.write(size-64<<10, patch)
			w.write(0, patch)
			w.close()
		}
		s.clock.Advance(20 * time.Minute)
		s.round()
		if !wrote {
			t.Fatal("no chunk carried the end of the file")
		}

		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("Drive holds a version that never was here")
		}
		if !s.row(it.Ino).Dirty {
			t.Fatal("the file written during its upload counts as clean")
		}
		want := append([]byte(nil), content...)
		copy(want[size-64<<10:], patch)
		copy(want, patch)
		s.uploadAll()
		if !bytes.Equal(s.inDrive("f.bin").Content, want) {
			t.Fatal("the written file went up different")
		}
	})
}

func TestWriteBeforeTheLastChunkCompletesNothing(t *testing.T) {
	t.Parallel()
	for name, when := range map[string]func(from int64) bool{
		"between chunks":       func(from int64) bool { return from > 0 },
		"while the tail seals": func(from int64) bool { return from == sealingTail },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			onStand(t, func(t *testing.T, s *stand) {
				s.smallSessions()
				hook := s.chunkHook()
				s.start()

				const size = sessionFrom + 4<<20 + 100<<10
				content := testenv.RandomBytes(size, 92)
				it := s.writeFile("", "f.bin", content)
				wrote := false
				*hook = func(from int64) {
					if wrote || !when(from) {
						return
					}
					wrote = true
					w := s.writer(s.row(it.Ino))
					w.write(0, []byte("changed"))
					w.close()
				}
				s.clock.Advance(20 * time.Minute)
				s.round()
				if !wrote {
					t.Fatal("the write never came")
				}
				for _, f := range s.emu.Children(s.emu.Root()) {
					if f.Name == "f.bin" {
						t.Fatal("a session written into before its end put a file in Drive")
					}
				}
				copy(content, "changed")
				s.uploadAll()
				if !bytes.Equal(s.inDrive("f.bin").Content, content) {
					t.Fatal("the written file went up different")
				}
			})
		})
	}
}

func TestSessionOfAFileRemovedHereGoesWithIt(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		id := s.fromDrive("f.bin", testenv.RandomBytes(sessionFrom, 1380))
		s.smallSessions()
		s.start()
		s.rewrite("f.bin", testenv.RandomBytes(sessionFrom, 1381))

		s.emu.Limits.SetUploadLimitReached(true)
		s.emu.Limits.RefuseUploadsOnChunks(true)
		s.clock.Advance(20 * time.Minute)
		s.round()
		ino := s.item("f.bin").Ino
		if ses, err := s.store.Local().UploadSession(ino); err != nil || ses.Address == "" {
			t.Fatalf("scenario not built: the cut upload left no session (%v)", err)
		}
		s.remove("f.bin")
		s.emu.Limits.SetUploadLimitReached(false)
		s.emu.Limits.RefuseUploadsOnChunks(false)
		s.uploadAll()
		if ses, err := s.store.Local().UploadSession(ino); err != nil || ses.Address != "" {
			t.Fatalf("the session of a file removed here stays (%v)", err)
		}
		s.emu.Update(id, func(f *driveemulator.File) { f.Trashed = false })
		s.poll()
		want := testenv.RandomBytes(sessionFrom, 1382)
		s.rewrite("f.bin", want)
		s.emu.ResetRequests()
		s.uploadAll()
		if u := s.uploadsSeen(); u.sessions != 1 {
			t.Fatalf("the new content went up in %d new sessions, want one", u.sessions)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, want) {
			t.Fatal("Drive holds other content")
		}
	})
}
