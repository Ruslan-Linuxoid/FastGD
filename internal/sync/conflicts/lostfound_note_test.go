//go:build testhooks

package conflicts_test

import (
	"bytes"
	"context"
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestNoteOfAConflictStaysHere(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.Poll(t, env)
	fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	fstest.UploadAll(t, env)
	for _, f := range env.Emu.All() {
		if fstest.IsNote(f.Name) {
			t.Fatalf("the note went to Drive as %q", f.Name)
		}
	}
	if n := fstest.LostFiles(t, env); n != 1 {
		t.Fatalf("status counts %d files in Lost and Found, want the local version alone", n)
	}
}

func TestNoteGoesWithItsFile(t *testing.T) {
	t.Parallel()
	for name, gone := range map[string]func(env *testenv.Env, dir, as string){
		"taken out": func(env *testenv.Env, dir, as string) { fstest.Rename(t, env, dir, as, "", "mine.odt") },
		"deleted": func(env *testenv.Env, dir, as string) {
			if err := env.FS.Names.Unlink(env.MustResolve(dir).Ino, as); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				env := testenv.New(t)
				id, local := fstest.Report(t, env)
				env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
				fstest.Poll(t, env)
				dir := fstest.LostDir + "/Reports/2026"
				as := fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
				rec := &fstest.Recorder{}
				env.FS.SetNotifier(rec)
				in := env.MustResolve(dir).Ino
				gone(env, dir, as)

				fstest.RequireNoLost(t, env)

				testenv.WaitUntil(t, func() bool { return fstest.Heard(rec, in, as+fstest.NoteSuffix) })
				if name == "taken out" {
					if got := fstest.ReadAll(t, env, "mine.odt"); !bytes.Equal(got, local) {
						t.Fatal("the file taken out of Lost and Found reads different")
					}
				}
			})
		})
	}
}

func TestNoteOfAFileDeletedWhileOpenGoesWhenItCloses(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.Poll(t, env)
	dir := fstest.LostDir + "/Reports/2026"
	as := fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve(dir+"/"+as).Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.FS.Names.Unlink(env.MustResolve(dir).Ino, as); err != nil {
		t.Fatal(err)
	}
	if got := fstest.MustRead(t, env, fh, 0, len(local)); !bytes.Equal(got, local) {
		t.Fatal("the open file does not read on after it was deleted")
	}
	env.FS.Files.Release(fh)
	fstest.RequireNoLost(t, env)
}
