//go:build testhooks

package saveover_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestSwapCutByAKillIsFinishedAtTheStart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("new content"))
	had := fstest.Item(t, env, "doc.tmp").ID
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")

	if err := env.FS.Store().SetState(statekeys.Swapped.Of(id), had); err != nil {
		t.Fatal(err)
	}
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	content := filesystem.ContentDir(env.Dir)
	if err := os.MkdirAll(filepath.Dir(contentcache.PathIn(content, had)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(contentcache.PathIn(content, id), contentcache.PathIn(content, had)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(contentcache.PathIn(content, id), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Open(); err != nil {
		t.Fatal(err)
	}
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "new content" {
		t.Fatalf("after the start doc.txt reads %q", got)
	}
	fstest.UploadAll(t, env)
	fstest.RequireSaved(t, env, id, "doc.txt", "new content", 2)
}

func TestWriterOfTheRenamedFileGoesOn(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	_, fh := fstest.CreateFile(t, env, "", "doc.tmp")
	fstest.Write(t, env, fh, 0, []byte("first half, "))
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	fstest.Write(t, env, fh, 12, []byte("second half"))
	if got := fstest.MustRead(t, env, fh, 0, 23); string(got) != "first half, second half" {
		t.Fatalf("the handle reads %q", got)
	}
	env.FS.Files.Release(fh)
	fstest.UploadAll(t, env)
	fstest.RequireSaved(t, env, id, "doc.txt", "first half, second half", 2)
}

func TestReaderOfTheSavedOverFileKeepsItsVersion(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fh := fstest.OpenFile(t, env, "doc.txt")
	if got := fstest.MustRead(t, env, fh, 0, 3); string(got) != "old" {
		t.Fatalf("the handle reads %q", got)
	}
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("new"))
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	if got := fstest.MustRead(t, env, fh, 0, 3); string(got) != "old" {
		t.Fatalf("after the save the handle reads %q", got)
	}
	env.FS.Files.Release(fh)
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "new" {
		t.Fatalf("doc.txt reads %q", got)
	}
	fstest.UploadAll(t, env)
	fstest.RequireSaved(t, env, id, "doc.txt", "new", 2)
}
