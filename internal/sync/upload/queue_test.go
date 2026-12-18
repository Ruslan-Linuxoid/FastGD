package upload_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestTheRecordOfAnUploadWaitsForAnApplicationOfItsFile(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.Mkdir(s.emu.Root(), "A")
		s.start()
		s.poll()
		ino := s.writeFile("A", "f.txt", []byte("written here")).Ino

		apply, err := s.queue.Acquire(context.Background(), false, actionqueue.Apply, actionqueue.File(uint64(ino)))
		if err != nil {
			t.Fatal(err)
		}
		s.clock.Advance(20 * time.Minute)
		done := make(chan struct{})
		go func() {
			s.round()
			close(done)
		}()
		synctest.Wait()
		if !s.row(ino).Dirty {
			t.Fatal("the upload was recorded while an application of its file went")
		}
		apply.Done()
		<-done
		if s.row(ino).Dirty {
			t.Fatal("the upload was not recorded once the application ended")
		}
	})
}

func TestAHeldUploadHoldsUpNoOtherFile(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.WriteFile(s.emu.Mkdir(s.emu.Root(), "A"), "b.txt", []byte("in drive"))
		s.start()
		s.poll()
		s.writeFile("A", "a.txt", []byte("written here"))
		release := s.emu.HoldUploads()
		s.clock.Advance(20 * time.Minute)
		done := make(chan struct{})
		go func() {
			s.round()
			close(done)
		}()
		testenv.WaitUntil(t, func() bool { return s.emu.UploadsWaiting() > 0 })
		other := make(chan struct{})
		go func() {
			defer close(other)
			if got := s.read("A/b.txt"); string(got) != "in drive" {
				t.Errorf("the other file reads %q", got)
			}
			w := s.writer(s.item("A/b.txt"))
			w.write(0, []byte("written"))
			w.close()
		}()
		synctest.Wait()
		select {
		case <-other:
		default:
			release()
			t.Fatal("a read and a write of another file wait for the upload Drive holds up")
		}
		release()
		<-done
	})
}
