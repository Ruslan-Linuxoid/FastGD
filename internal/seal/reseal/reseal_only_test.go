//go:build testhooks

package reseal_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func resealed(t *testing.T, env *testenv.Env) (string, []byte) {
	t.Helper()
	content := testenv.RandomBytes(64<<10, 470)
	id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", content)
	env.Start()
	fstest.ReadAll(t, env, "f.bin")
	if err := env.FS.MarkResealed(env.MustResolve("f.bin").Ino); err != nil {
		t.Fatal(err)
	}
	if it := fstest.Item(t, env, "f.bin"); !it.Dirty || !it.ResealOnly {
		t.Fatalf("scenario not built: the resealed file is dirty=%v, reseal alone %v", it.Dirty, it.ResealOnly)
	}
	env.Emu.ResetRequests()
	return id, content
}

func changedInDrive(t *testing.T, env *testenv.Env, id string) []byte {
	t.Helper()
	theirs := testenv.RandomBytes(10000, 471)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	fstest.Poll(t, env)
	return theirs
}

func TestAResealGivesWayToANewerVersionInDrive(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, _ := resealed(t, env)
	theirs := changedInDrive(t, env, id)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, theirs) {
		t.Fatal("the file does not read as Drive's version")
	}
	if it := fstest.Item(t, env, "f.bin"); it.Dirty || it.ResealOnly {
		t.Fatalf("the file that gave way is dirty=%v, reseal alone %v", it.Dirty, it.ResealOnly)
	}
	if fstest.HasLost(env) {
		t.Fatal("Lost and Found keeps a copy of a reseal")
	}
}

func TestAResealDeletedInDriveLeavesNoCopy(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, _ := resealed(t, env)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Trashed = true })
	fstest.Poll(t, env)
	if _, err := env.Resolve("f.bin"); err == nil {
		t.Fatal("the file Drive deleted is still there")
	}
	if fstest.HasLost(env) {
		t.Fatal("Lost and Found keeps a copy of a reseal Drive deleted")
	}
}

func TestAWriteOfTheOwnerMakesAResealAChange(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := resealed(t, env)
	patch := testenv.RandomBytes(4096, 472)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 8192, patch)
	env.FS.Files.Release(fh)
	copy(local[8192:], patch)
	if it := fstest.Item(t, env, "f.bin"); !it.Dirty || it.ResealOnly {
		t.Fatalf("after the write of the owner the file is dirty=%v, reseal alone %v", it.Dirty, it.ResealOnly)
	}
	theirs := changedInDrive(t, env, id)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, theirs) {
		t.Fatal("the file does not read as Drive's version")
	}
	fstest.RequireShelved(t, env, "", "f", ".bin", local)
}

func TestAWriteBetweenTheGivingWayAndTheLockIsKept(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	local := []byte(nil)
	wrote := false
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(at string) error {

			if at != "reseal alone gives way" || wrote {
				return nil
			}
			wrote = true
			patch := testenv.RandomBytes(4096, 473)
			fh := fstest.OpenWriter(t, env, "f.bin", 0)
			fstest.Write(t, env, fh, 8192, patch)
			env.FS.Files.Release(fh)
			copy(local[8192:], patch)
			return nil
		}
	}
	id, content := resealed(t, env)
	local = content
	changedInDrive(t, env, id)
	if !wrote {
		t.Fatal("scenario not built: no write came between the giving way and the lock")
	}
	fstest.RequireShelved(t, env, "", "f", ".bin", local)
}

func TestAResealAloneOutlivesARestart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, _ := resealed(t, env)
	env.Restart()
	if it := fstest.Item(t, env, "f.bin"); !it.Dirty || !it.ResealOnly {
		t.Fatalf("after a restart the resealed file is dirty=%v, reseal alone %v", it.Dirty, it.ResealOnly)
	}
	changedInDrive(t, env, id)
	if fstest.HasLost(env) {
		t.Fatal("after a restart Lost and Found keeps a copy of a reseal")
	}
}

func TestAResealRenamedOverAFileIsAChange(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	target := env.Emu.WriteFile(env.Emu.Root(), "g.bin", testenv.RandomBytes(5000, 474))
	_, local := resealed(t, env)
	fstest.Rename(t, env, "", "f.bin", "", "g.bin")
	if it := fstest.Item(t, env, "g.bin"); it.ID != target || it.ResealOnly {
		t.Fatalf("scenario not built: the file renamed over is %s, reseal alone %v; want the fileId %s", it.ID,
			it.ResealOnly, target)
	}
	changedInDrive(t, env, target)
	fstest.RequireShelved(t, env, "", "g", ".bin", local)
}

func TestTwoMachinesResealingOneFileLeaveNoCopy(t *testing.T) {
	t.Parallel()
	one := testenv.New(t)
	path := filepath.Join(t.TempDir(), "seal.key")
	if err := encryption.Generate(path); err != nil {
		t.Fatal(err)
	}
	key, err := encryption.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	one.Emu.Update(one.Emu.Root(), func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
	})
	other := one.Beside()
	for _, env := range []*testenv.Env{one, other} {
		env.Tune = func(o *filesystem.Options) { o.Seal.Key = key }
	}
	id, content := resealed(t, one)
	other.Start()
	fstest.ReadAll(t, other, "f.bin")
	if err := other.FS.MarkResealed(other.MustResolve("f.bin").Ino); err != nil {
		t.Fatal(err)
	}
	one.Clock.Advance(20 * time.Minute)
	for _, env := range []*testenv.Env{one, other} {
		env.FS.SyncOnce(context.Background())
	}
	if n := len(one.Emu.Revisions(id)); n > 2 {
		t.Fatalf("Drive holds %d revisions of the file, want two at most", n)
	}
	for name, env := range map[string]*testenv.Env{"one": one, "other": other} {
		if fstest.HasLost(env) {
			t.Fatalf("Lost and Found of %s keeps a copy", name)
		}
		if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
			t.Fatalf("the file reads on %s otherwise than it was", name)
		}
	}
}
