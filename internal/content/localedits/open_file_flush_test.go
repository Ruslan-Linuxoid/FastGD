//go:build testhooks

package localedits_test

import (
	"bytes"
	"context"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func requireFailedFlushKeptFileBack(t *testing.T, env *testenv.Env) {
	t.Helper()
	if it := fstest.Item(t, env, "f.bin"); !it.Dirty || it.LastError == "" {
		t.Fatalf("after a flush that failed the file is dirty %v with the error %q", it.Dirty, it.LastError)
	}
	if ps := fstest.Pieces(t, env, "f.bin"); len(ps) != 0 {
		t.Fatalf("a file that is not on the disk is recorded as cached: %v", ps)
	}
	for _, f := range env.Emu.All() {
		if f.Name == "f.bin" {
			t.Fatal("a file that did not reach the disk went to Drive")
		}
	}
}

func TestUploadedFileIsOnDiskBeforeItIsClean(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	content := testenv.RandomBytes(300<<10, 68)
	fstest.WriteFile(t, env, "", "f.bin", content)
	var syncs []bool
	failing := true
	env.FS.BeforeFlush(func(id string) error {
		it := fstest.Item(t, env, "f.bin")
		if id != it.ID {
			t.Errorf("the flush is of %s, want %s", id, it.ID)
		}
		syncs = append(syncs, it.Dirty)
		if failing {
			return syscall.EIO
		}
		return nil
	})
	env.Clock.Advance(time.Minute)
	env.FS.SyncOnce(context.Background())
	requireFailedFlushKeptFileBack(t, env)
	failing = false
	fstest.UploadAll(t, env)
	if it := fstest.Item(t, env, "f.bin"); it.Dirty {
		t.Fatal("the file is still dirty")
	}
	if !slices.Equal(syncs, []bool{true, true}) {
		t.Fatalf("the flushes found the file dirty %v, want one before each try to mark it clean", syncs)
	}
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, content) {
		t.Fatal("Drive has other content")
	}
}

func TestCuttingAnEmptyFileSendsNoContent(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "empty.txt", nil)
	env.Start()
	before := fstest.Item(t, env, "empty.txt").Mtime
	env.Clock.Advance(time.Hour)
	env.Emu.ResetRequests()
	fh := fstest.OpenWriter(t, env, "empty.txt", syscall.O_TRUNC)
	env.FS.Files.Release(fh)
	it := fstest.Item(t, env, "empty.txt")
	if it.Dirty || !it.Mtime.After(before) {
		t.Fatalf("the empty file is dirty %v, its time moved from %v to %v", it.Dirty, before, it.Mtime)
	}
	fstest.UploadAll(t, env)
	if content, _ := fstest.Uploads(env); content != 0 {
		t.Fatalf("%d requests sent content for an empty file", content)
	}
	if f, _ := env.Emu.Get(id); len(f.Content) != 0 {
		t.Fatalf("Drive holds %d bytes of the empty file", len(f.Content))
	}
}
