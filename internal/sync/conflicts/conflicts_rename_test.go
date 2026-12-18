//go:build testhooks

package conflicts_test

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestRenameAndTouchHereKeepsDrivesNameInOneUpdate(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	dir := env.Emu.Mkdir(env.Emu.Root(), "d")
	id := env.Emu.WriteFile(dir, "a.txt", []byte("x"))
	env.Start()
	fstest.Rename(t, env, "d", "a.txt", "d", "mine.txt")
	touched := env.Clock.Now().Add(time.Hour).Truncate(time.Millisecond)
	if err := env.FS.Files.SetMtime(env.MustResolve("d/mine.txt").Ino, touched); err != nil {
		t.Fatal(err)
	}
	env.Emu.Update(id, func(f *driveemulator.File) { f.Name = "theirs.txt" })
	env.Emu.ResetRequests()
	fstest.UploadAll(t, env)
	f, _ := env.Emu.Get(id)
	if f.Name != "theirs.txt" || !f.Modified.Equal(touched) {
		t.Fatalf("Drive holds %q of %v, want Drive's name with the time set here", f.Name, f.Modified)
	}
	if _, updates := fstest.Uploads(env); updates != 1 {
		t.Fatalf("the round sent %d updates, want one", updates)
	}
	if it := fstest.Item(t, env, "d/theirs.txt"); it.MetaDirty {
		t.Fatal("the file still has metadata to send")
	}
}
