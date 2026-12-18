//go:build testhooks

package filesystem_test

import (
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestWrittenFileReadsBackWithDriveDown(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	env.Emu.SetOffline(true)
	fstest.Mkdir(t, env, "", "new")
	_, fh := fstest.CreateFile(t, env, "new", "f.txt")
	fstest.Write(t, env, fh, 0, []byte("hello "))
	fstest.Write(t, env, fh, 6, []byte("world"))
	if err := env.FS.Files.Fsync(fh); err != nil {
		t.Fatal(err)
	}
	env.FS.Files.Release(fh)

	if got := fstest.ReadAll(t, env, "new/f.txt"); string(got) != "hello world" {
		t.Fatalf("read back %q", got)
	}
	if got := env.Names("new"); !slices.Equal(got, []string{"f.txt"}) {
		t.Fatalf("new lists %q", got)
	}
}

func TestLostAnswerOfACreateMakesNoSecondFile(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	ino, fh := fstest.CreateFile(t, env, "", "f.txt")
	fstest.Write(t, env, fh, 0, []byte("x"))
	env.FS.Files.Release(fh)

	env.Emu.Uploads.LoseUploadAnswers(1)
	fstest.UploadAll(t, env)
	it, _ := env.FS.Store().ByIno(stored.Ino(ino))
	if f := fstest.InDrive(t, env, "f.txt"); f.ID != it.ID || string(f.Content) != "x" {
		t.Fatalf("Drive has %s with %q, want %s", f.ID, f.Content, it.ID)
	}
	made := 0
	for _, f := range env.Emu.All() {
		if f.Name == "f.txt" {
			made++
		}
	}
	if made != 1 {
		t.Fatalf("Drive holds %d files of the name, want one", made)
	}
	if it.Dirty {
		t.Fatal("file still dirty after the retry")
	}
}
