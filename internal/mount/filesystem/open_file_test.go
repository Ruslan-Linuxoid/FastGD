//go:build testhooks

package filesystem_test

import (
	"context"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestCreateForReadingAndWriting(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	_, fh, err := env.FS.Files.Create(env.MustResolve("").Ino, "db.sqlite", syscall.O_RDWR)
	if err != nil {
		t.Fatal(err)
	}
	fstest.Write(t, env, fh, 0, []byte("page"))
	if got := fstest.MustRead(t, env, fh, 0, 4); string(got) != "page" {
		t.Fatalf("read through the same handle: %q", got)
	}
	env.FS.Files.Release(fh)
}

func requireOpenFileHeldBackUntilFlush(t *testing.T, flush func(env *testenv.Env, fh uint64) error) {
	t.Helper()
	env := testenv.New(t)
	env.Start()
	_, fh := fstest.CreateFile(t, env, "", "log.txt")
	defer env.FS.Files.Release(fh)
	fstest.Write(t, env, fh, 0, []byte("one "))

	for range 6 {
		env.Clock.Advance(12 * time.Hour)
		env.FS.SyncOnce(context.Background())
	}
	if it := fstest.Item(t, env, "log.txt"); !it.Dirty {
		t.Fatal("a file that is written into and not flushed went to Drive")
	}
	if n := len(env.Emu.All()); n != 0 {
		t.Fatalf("Drive holds %d items, want none", n)
	}
	if err := flush(env, fh); err != nil {
		t.Fatal(err)
	}

	env.Clock.Advance(3 * time.Second)
	env.FS.SyncOnce(context.Background())
	if it := fstest.Item(t, env, "log.txt"); it.Dirty {
		t.Fatal("the flushed file did not go to Drive")
	}
	if f := fstest.InDrive(t, env, "log.txt"); string(f.Content) != "one " {
		t.Fatalf("Drive has %q", f.Content)
	}

	fstest.Write(t, env, fh, 4, []byte("two"))
	env.Clock.Advance(12 * time.Hour)
	env.FS.SyncOnce(context.Background())
	if f := fstest.InDrive(t, env, "log.txt"); string(f.Content) != "one " {
		t.Fatalf("after a write that was not flushed Drive has %q", f.Content)
	}
}

func TestOpenFileGoesToDriveOnlyAfterAFlush(t *testing.T) {
	t.Parallel()
	for name, flush := range map[string]func(env *testenv.Env, fh uint64) error{
		"fsync": func(env *testenv.Env, fh uint64) error { return env.FS.Files.Fsync(fh) },
		"a read": func(env *testenv.Env, fh uint64) error {
			_, err := env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 2))
			return err
		},
		"a read through another handle": func(env *testenv.Env, _ uint64) error {
			fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("log.txt").Ino, syscall.O_RDONLY)
			if err != nil {
				return err
			}
			defer env.FS.Files.Release(fh)
			_, err = env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 2))
			return err
		},
		"a truncation": func(env *testenv.Env, _ uint64) error {
			return env.FS.Files.Truncate(context.Background(), env.MustResolve("log.txt").Ino, 4)
		},
		"the close of another writer": func(env *testenv.Env, _ uint64) error {
			fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("log.txt").Ino, syscall.O_WRONLY)
			if err != nil {
				return err
			}
			env.FS.Files.Release(fh)
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			requireOpenFileHeldBackUntilFlush(t, flush)
		})
	}
}

func TestFolderCreateRetryMakesOneFolder(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.Mkdir(t, env, "", "dir")
	env.Emu.Uploads.LoseUploadAnswers(1)
	fstest.UploadAll(t, env)
	fstest.InDrive(t, env, "dir")
	if it := fstest.Item(t, env, "dir"); !it.RExists || it.Attempts != 0 {
		t.Fatalf("after the retry: %+v", it)
	}
}
