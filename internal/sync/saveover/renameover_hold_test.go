//go:build testhooks

package saveover_test

import (
	"context"
	"errors"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
)

func requireSwapsWait(t *testing.T, env *testenv.Env, want int) {
	t.Helper()
	waits, err := saveover.Waits(env.FS.Store().Read())
	if err != nil || len(waits) != want {
		t.Fatalf("swaps that wait: %v, %v; want %d", waits, err, want)
	}
}

func requireSavedUnder(t *testing.T, env *testenv.Env, id, content string) {
	t.Helper()
	if f, _ := env.Emu.Get(id); f.Trashed || f.Name != "doc.txt" || string(f.Content) != content {
		t.Fatalf("the file saved over: trashed %v, named %q, %q; want %q", f.Trashed, f.Name, f.Content, content)
	}
	if f := fstest.InDrive(t, env, "doc.txt"); f.ID != id {
		t.Fatalf("doc.txt in Drive is the file %s, want %s", f.ID, id)
	}
	requireSwapsWait(t, env, 0)
}

func TestASavedFileRemovedWhileItsSwapWaitsLeavesTheTargetTrashed(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		fstest.Unlink(t, env, "", "doc.txt")
		release()
		<-done
		fstest.UploadAll(t, env)
		if f, _ := env.Emu.Get(id); !f.Trashed {
			t.Fatal("the file saved over is out of Drive's trash after the saved file was removed")
		}
		requireSwapsWait(t, env, 0)
	})
}

func TestASecondSaveWhileTheSwapWaitsIsTheOneSwapped(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		fstest.WriteFile(t, env, "", "doc.tmp2", []byte("saved again"))
		fstest.Rename(t, env, "", "doc.tmp2", "", "doc.txt")
		requireSwapsWait(t, env, 1)
		release()
		<-done
		fstest.UploadAll(t, env)
		requireSavedUnder(t, env, id, "saved again")
	})
}

func TestASwapWaitsWhileTheSavedFileIsOpenForWriting(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		fh := fstest.OpenWriter(t, env, "doc.txt", syscall.O_TRUNC)
		fstest.Write(t, env, fh, 0, []byte("written while open"))
		release()
		<-done
		env.FS.SyncOnce(context.Background())
		if f, _ := env.Emu.Get(id); f.Trashed {
			t.Fatal("the file saved over went to the trash while the saved file was open for writing")
		}
		env.FS.Files.Release(fh)
		fstest.UploadAll(t, env)
		requireSavedUnder(t, env, id, "written while open")
	})
}

func TestAKillAmidTheUploadOfTheTargetKeepsTheSwap(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		env.FS.BeforeRecord(func() error { return errors.New("killed before the record") })
		release()
		<-done
		if f, _ := env.Emu.Get(id); string(f.Content) != "edited here" {
			t.Fatalf("scenario not built: Drive holds %q", f.Content)
		}
		env.Restart()
		fstest.UploadAll(t, env)
		requireSavedUnder(t, env, id, "saved")
	})
}

func TestAnUnrecordedUploadOfTheTargetIsRecordedForTheSwap(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		failed := false
		env.FS.BeforeRecord(func() error {
			if failed {
				return nil
			}
			failed = true
			return errors.New("the record failed")
		})
		release()
		<-done
		fstest.UploadAll(t, env)
		requireSavedUnder(t, env, id, "saved")
	})
}

func TestASwapWaitsWhileTheTargetIsOpenForWriting(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		env.Start()
		fh := fstest.OpenWriter(t, env, "doc.txt", syscall.O_TRUNC)
		fstest.Write(t, env, fh, 0, []byte("edited here"))
		if err := env.FS.Files.Fsync(fh); err != nil {
			t.Fatal(err)
		}
		release := env.Emu.HoldUploads()
		done := make(chan struct{})
		go func() {
			env.FS.SyncOnce(context.Background())
			close(done)
		}()
		testenv.WaitUntil(t, func() bool { return env.Emu.UploadsWaiting() == 1 })
		fstest.WriteFile(t, env, "", "doc.tmp", []byte("saved"))
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		release()
		<-done
		env.Clock.Advance(20 * time.Minute)
		env.FS.SyncOnce(context.Background())
		requireSwapsWait(t, env, 1)
		if f, _ := env.Emu.Get(id); f.Trashed {
			t.Fatal("the file saved over went to the trash while a program held it open for writing")
		}
		env.FS.Files.Release(fh)
		fstest.UploadAll(t, env)
		requireSavedUnder(t, env, id, "saved")
	})
}
