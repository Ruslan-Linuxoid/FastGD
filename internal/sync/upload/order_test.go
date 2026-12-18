package upload_test

import (
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestParentsGoBeforeChildren(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.mkdir("", "a")
		s.mkdir("a", "b")
		s.mkdir("a/b", "c")
		s.writeFile("a/b/c", "deep.txt", []byte("d"))
		s.writeFile("", "top.txt", []byte("t"))
		s.clock.Advance(time.Minute)

		s.round()
		kids := s.emu.Children(s.emu.Root())
		names := make([]string, 0, len(kids))
		for _, f := range kids {
			names = append(names, f.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, []string{"a", "top.txt"}) {
			t.Fatalf("after round one the root holds %q", names)
		}
		s.uploadAll()
		if f := s.inDrive("a", "b", "c", "deep.txt"); string(f.Content) != "d" {
			t.Fatalf("deep.txt has %q", f.Content)
		}
	})
}

func TestAnItemWaitsForItsFolderWithNoOperationOfIt(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.mkdir("", "a")
		s.writeFile("a", "f.txt", []byte("f"))
		dir, ino := s.item("a").Ino, s.item("a/f.txt").Ino
		if err := s.store.InTx("leave the folder with no operation", func(tx database.Tx) error {
			if _, err := tx.Exec(`DELETE FROM op_deps WHERE needs IN (SELECT id FROM ops WHERE ino = ?)`, dir); err != nil {
				return err
			}
			_, err := tx.Exec(`DELETE FROM ops WHERE ino = ?`, dir)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		s.clock.Advance(time.Minute)
		s.round()
		if it := s.tried(ino); it.Attempts != 0 || it.LastError != "" {
			t.Fatalf("the file in a folder not in Drive was tried %d times, the last with %q", it.Attempts, it.LastError)
		}
	})
}

func (s *stand) retryAtItsTime(ino stored.Ino, attempt int) time.Duration {
	s.t.Helper()
	it := s.tried(ino)
	if it.Attempts != attempt || it.LastError == "" {
		s.t.Fatalf("attempt %d: stored attempts %d, error %q", attempt, it.Attempts, it.LastError)
	}
	wait := it.NextTry.Sub(s.clock.Now())

	s.clock.Advance(wait - time.Millisecond)
	if s.round() != 0 {
		s.t.Fatalf("attempt %d retried before its backoff ended", attempt)
	}
	s.clock.Advance(time.Millisecond)
	s.round()
	return wait
}

func requireBackoffsGrowToTheCap(t *testing.T, waits []time.Duration) {
	t.Helper()
	if w := waits[0]; w < 5*time.Second || w > 6*time.Second {
		t.Fatalf("first backoff %v, want 5s to 6s", w)
	}
	for i := 1; i < len(waits); i++ {
		if waits[i] > 15*time.Minute {
			t.Fatalf("backoff %d is %v, over the 15 minute cap", i, waits[i])
		}
	}
	if last := waits[len(waits)-1]; last < 12*time.Minute {
		t.Fatalf("backoff after 12 attempts is %v, want about 15 minutes", last)
	}
}

func TestFailingItemBacksOffAlone(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()

		s.emu.SetUploadFault(func(name string) int {
			if name == "bad.txt" {
				return 408
			}
			return 0
		})
		bad := s.writeFile("", "bad.txt", []byte("b"))
		s.writeFile("", "good.txt", []byte("g"))
		s.clock.Advance(time.Minute)
		s.round()
		s.inDrive("good.txt")

		var waits []time.Duration
		for attempt := 1; attempt <= 12; attempt++ {
			waits = append(waits, s.retryAtItsTime(bad.Ino, attempt))
		}
		requireBackoffsGrowToTheCap(t, waits)
	})
}

func TestFourUploadsAtOnce(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		for _, name := range []string{"1", "2", "3", "4", "5", "6"} {
			s.writeFile("", name, []byte(name))
		}
		s.clock.Advance(time.Minute)
		release := s.emu.HoldUploads()
		done := make(chan struct{})
		go func() {
			s.round()
			close(done)
		}()
		testenv.WaitUntil(t, func() bool { return s.emu.UploadsWaiting() == 4 })
		release()
		<-done

		if n := s.emu.Uploads.MaxUploadsAtOnce(); n != 4 {
			t.Fatalf("%d uploads at once, want 4", n)
		}
		s.uploadAll()
		if n := len(s.emu.Children(s.emu.Root())); n != 6 {
			t.Fatalf("%d files in Drive, want 6", n)
		}
	})
}

func TestBackoffVaries(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.emu.SetUploadFault(func(string) int { return 408 })
		names := []string{"a", "b", "c", "d"}
		inos := make([]stored.Ino, 0, len(names))
		for _, name := range names {
			inos = append(inos, s.writeFile("", name, []byte(name)).Ino)
		}
		s.clock.Advance(time.Minute)
		s.round()
		waits := map[time.Duration]bool{}
		for _, ino := range inos {
			w := s.tried(ino).NextTry.Sub(s.clock.Now())
			if w < 5*time.Second || w > 15*time.Minute {
				t.Fatalf("first backoff %v is outside 5s..15m", w)
			}
			waits[w] = true
		}
		if len(waits) < 2 {
			t.Fatal("four items got the same backoff: no spread")
		}
	})
}
