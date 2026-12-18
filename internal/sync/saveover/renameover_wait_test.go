//go:build testhooks

package saveover_test

import (
	"context"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func saveOverUpload(t *testing.T, env *testenv.Env) (id string, release func(), done chan struct{}) {
	t.Helper()
	id = env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fh := fstest.OpenWriter(t, env, "doc.txt", syscall.O_TRUNC)
	fstest.Write(t, env, fh, 0, []byte("edited here"))
	env.FS.Files.Release(fh)
	release = env.Emu.HoldUploads()
	done = make(chan struct{})
	go func() {
		env.FS.SyncOnce(context.Background())
		close(done)
	}()
	testenv.WaitUntil(t, func() bool { return env.Emu.UploadsWaiting() == 1 })
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("saved"))
	return id, release, done
}

func requireSwappedAfterUpload(t *testing.T, env *testenv.Env, id string) {
	t.Helper()
	if f, _ := env.Emu.Get(id); f.Trashed || f.Name != "doc.txt" || string(f.Content) != "saved" {
		t.Fatalf("the file saved over: trashed %v, named %q, %q", f.Trashed, f.Name, f.Content)
	}
	if got := len(env.Emu.Revisions(id)); got != 3 {
		t.Fatalf("the file saved over has %d revisions, want 3", got)
	}
	if it := fstest.Item(t, env, "doc.txt"); it.ID != id {
		t.Fatalf("doc.txt has the fileId %s, want %s", it.ID, id)
	}
	if f := fstest.InDrive(t, env, "doc.txt"); f.ID != id {
		t.Fatalf("doc.txt in Drive is the file %s, want %s", f.ID, id)
	}
}

func TestRenameOverAFileBeingUploadedSwapsOnceItEnds(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "saved" {
			t.Fatalf("doc.txt reads %q while its swap waits", got)
		}

		again := make(chan struct{})
		go func() {
			env.FS.SyncOnce(context.Background())
			close(again)
		}()
		synctest.Wait()
		if f, _ := env.Emu.Get(id); f.Trashed {
			t.Fatal("the file saved over went to the trash while its upload was under way")
		}
		for _, f := range env.Emu.All() {
			if f.ID != id && f.Name == "doc.txt" {
				t.Fatalf("the saved file went to Drive as %s while its swap waited", f.ID)
			}
		}
		release()
		<-done
		<-again
		fstest.UploadAll(t, env)
		requireSwappedAfterUpload(t, env, id)
	})
}

func TestRenameOverAFileWhoseUploadEndsSoonSwaps(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		go func() {
			time.Sleep(100 * time.Millisecond)
			release()
		}()
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		if it := fstest.Item(t, env, "doc.txt"); it.ID != id {
			t.Fatalf("doc.txt has the fileId %s right after the rename, want %s", it.ID, id)
		}
		<-done
		fstest.UploadAll(t, env)
		requireSwappedAfterUpload(t, env, id)
	})
}

func TestASwapThatWaitsGoesOnAfterAKill(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		release()
		<-done
		if err := env.FS.Close(); err != nil {
			t.Fatal(err)
		}
		env.FS = nil

		if err := fstest.ExecSQL(env.Dir+"/meta.db", `UPDATE ops SET state = 1`); err != nil {
			t.Fatal(err)
		}
		env.Start()
		fstest.UploadAll(t, env)
		requireSwappedAfterUpload(t, env, id)
	})
}
