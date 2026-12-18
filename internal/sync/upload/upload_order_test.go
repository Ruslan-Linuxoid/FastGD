//go:build testhooks

package upload_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestOwnUploadComingBackIsNotForeign(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	content := testenv.RandomBytes(3*fstest.Big/2, 31)
	fstest.WriteFile(t, env, "", "f.bin", content)
	fstest.UploadAll(t, env)
	rec := &fstest.Recorder{}
	env.FS.SetNotifier(rec)
	ino := env.MustResolve("f.bin").Ino
	fstest.Poll(t, env)
	for _, n := range rec.Inodes {
		if n == fstest.FmtInode(ino, true) {
			t.Fatalf("the daemon's own upload dropped the file's pages: %q", rec.Inodes)
		}
	}
	env.Emu.SetOffline(true)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("the daemon's own upload dropped the cached content")
	}
}

func TestOwnUploadComingBackKeepsLaterWrites(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	_, fh := fstest.CreateFile(t, env, "", "f.txt")
	fstest.Write(t, env, fh, 0, []byte("v1"))
	env.Clock.Advance(5*time.Minute + time.Second)
	env.FS.SyncOnce(context.Background())

	fstest.Write(t, env, fh, 2, []byte(" and v2"))
	fstest.Poll(t, env)
	if got := fstest.ReadAll(t, env, "f.txt"); string(got) != "v1 and v2" {
		t.Fatalf("the report of the earlier upload replaced local writes: %q", got)
	}
	if it := fstest.Item(t, env, "f.txt"); !it.Dirty {
		t.Fatal("the report of the earlier upload made the file clean")
	}
	env.FS.Files.Release(fh)
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "f.txt"); string(f.Content) != "v1 and v2" {
		t.Fatalf("Drive has %q", f.Content)
	}
}
