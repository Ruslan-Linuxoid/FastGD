package upload_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func (s *stand) requireSyncNowSendsAll() {
	s.t.Helper()
	left, err := s.SyncNow(context.Background())
	if err != nil || left != 0 {
		s.t.Fatalf("the sync left %d operations: %v", left, err)
	}
	for name, want := range map[string]string{"failed.txt": "failed once", "open.txt": "written so far", "empty.txt": ""} {
		if f := s.inDrive(name); !bytes.Equal(f.Content, []byte(want)) {
			s.t.Fatalf("Drive holds %q as %q, want %q", name, f.Content, want)
		}
	}
}

func TestSyncNowSendsWhatWaitsOutADelay(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()

		failed := s.writeFile("", "failed.txt", []byte("failed once")).Ino
		s.emu.SetOffline(true)
		s.round()
		s.emu.SetOffline(false)
		if it := s.tried(failed); !it.Dirty || it.Attempts != 1 {
			t.Fatalf("scenario not built: the file is dirty %v after %d tries", it.Dirty, it.Attempts)
		}

		open := s.create("", "open.txt")
		open.write(0, []byte("written so far"))
		empty := s.create("", "empty.txt")
		defer empty.close()
		if n := s.round(); n != 0 {
			t.Fatalf("scenario not built: an upload round sent %d operations", n)
		}
		if n := len(s.emu.All()); n != 0 {
			t.Fatalf("scenario not built: Drive holds %d items", n)
		}

		s.requireSyncNowSendsAll()

		open.write(14, []byte(", and more"))
		open.close()
		s.uploadAll()
		if f := s.inDrive("open.txt"); string(f.Content) != "written so far, and more" {
			t.Fatalf("after the sync the open file went to Drive as %q", f.Content)
		}
	})
}

func TestSyncNowTellsWhatDriveDidNotTake(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		ctx := context.Background()
		s.mkdir("", "dir")
		s.writeFile("dir", "in.txt", []byte("in a new folder"))
		stuck := s.writeFile("", "stuck.txt", []byte("stuck")).Ino

		s.emu.SetOffline(true)
		start := time.Now()
		left, err := s.SyncNow(ctx)
		if err != nil || left != 3 {
			t.Fatalf("without the network the sync left %d operations: %v, want all three", left, err)
		}
		if took := time.Since(start); took > time.Minute {
			t.Fatalf("without the network the sync took %v", took)
		}
		s.emu.SetOffline(false)

		s.emu.SetUploadFault(func(name string) int {
			if name == "stuck.txt" {
				return http.StatusBadRequest
			}
			return 0
		})

		left, err = s.SyncNow(ctx)
		if err != nil || left != 1 {
			t.Fatalf("with one file refused the sync left %d operations: %v", left, err)
		}
		if f := s.inDrive("dir", "in.txt"); string(f.Content) != "in a new folder" {
			t.Fatalf("the file in the new folder went to Drive as %q", f.Content)
		}
		if it := s.tried(stuck); !it.Dirty || it.LastError == "" {
			t.Fatalf("the refused file is dirty %v with the error %q", it.Dirty, it.LastError)
		}
	})
}

func TestSyncNowKeepsTheWaitsDriveSet(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		ino := s.writeFile("", "refused.txt", []byte("refused")).Ino
		s.emu.SetUploadFault(func(string) int { return http.StatusBadRequest })
		s.round()
		tries := s.tried(ino).Attempts
		if tries == 0 {
			t.Fatal("scenario not built: the file was not tried")
		}
		for range 3 {
			if left, err := s.SyncNow(context.Background()); err != nil || left != 1 {
				t.Fatalf("the sync left %d operations: %v", left, err)
			}
		}
		if it := s.tried(ino); it.Attempts != tries {
			t.Fatalf("three syncs tried the refused file %d more times", it.Attempts-tries)
		}
	})
}

func TestSyncCalledOffWhileTheUploadsAreTakenEndsAtOnce(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		for i := range 4 {
			s.writeFile("", fmt.Sprintf("long%d.bin", i), []byte("long upload"))
		}
		s.clock.Advance(time.Minute)
		release := s.emu.HoldUploads()
		held := make(chan struct{})
		go func() {
			s.round()
			close(held)
		}()
		testenv.WaitUntil(t, func() bool { return s.emu.UploadsWaiting() == 4 })
		s.writeFile("", "late.txt", []byte("late"))
		s.clock.Advance(time.Minute)
		ctx, cancel := context.WithCancel(context.Background())
		synced := make(chan error, 1)
		go func() {
			_, err := s.SyncNow(ctx)
			synced <- err
		}()
		time.Sleep(100 * time.Millisecond)
		cancel()
		select {
		case err := <-synced:
			if err == nil {
				t.Fatal("a sync called off reports it sent everything")
			}
		case <-time.After(5 * time.Second):

			release()
			t.Fatal("a sync called off while the uploads are taken does not end")
		}
		release()
		<-held
		s.uploadAll()
		if f := s.inDrive("late.txt"); string(f.Content) != "late" {
			t.Fatal("the file of the sync called off did not go in a later round")
		}
	})
}
