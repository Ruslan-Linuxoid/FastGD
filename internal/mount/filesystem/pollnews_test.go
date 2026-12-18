//go:build testhooks

package filesystem_test

import (
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

const dropLine = "Drive has another version of a file: its cached content"

func TestAPollThatDropsTheContentOfAFileTellsIt(t *testing.T) {
	t.Parallel()
	env, _ := fstest.FromDrive(t, 1<<20, 1950)
	id := fstest.Item(t, env, "f.bin").ID
	fstest.ReadAll(t, env, "f.bin")
	env.Emu.Update(id, func(f *driveemulator.File) { f.Name = "g.bin" })
	fstest.Poll(t, env)
	if got := env.Logs(dropLine); len(got) != 0 {
		t.Fatalf("a rename in Drive tells %q", got)
	}
	next := testenv.RandomBytes(1<<20, 1951)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = next })
	fstest.Poll(t, env)
	if got := env.Logs(dropLine); len(got) != 1 || !strings.Contains(got[0], id) {
		t.Fatalf("a new version of the bytes tells %q, want one line of %s", got, id)
	}
}

func TestAPollThatKeepsTheContentWrittenHereTellsNoDrop(t *testing.T) {
	t.Parallel()
	env, _ := fstest.FromDrive(t, 1<<20, 1952)
	id := fstest.Item(t, env, "f.bin").ID
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 0, []byte("written here"))
	env.FS.Files.Release(fh)
	next := testenv.RandomBytes(1<<20, 1953)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = next })
	fstest.Poll(t, env)
	if got := env.Logs(dropLine); len(got) != 0 {
		t.Fatalf("a file written here tells %q", got)
	}
}
