//go:build testhooks

package conflicts_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestALocalVersionInLostAndFoundStaysOutOfDrive(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	theirs := testenv.RandomBytes(10000, 402)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	as := fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	if n := fstest.WritesToDrive(env); n != 0 {
		t.Fatalf("%d requests changed Drive", n)
	}
	if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, theirs) {
		t.Fatal("Drive's version changed")
	}
	requireLostStaysOutOfDrive(t, env, as, local)
}

func TestALocalVersionOfAFileDeletedInDriveStaysOutOfDrive(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	env.Emu.Delete(id)
	fstest.Poll(t, env)
	as := fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	fstest.UploadAll(t, env)
	if n := fstest.WritesToDrive(env); n != 0 {
		t.Fatalf("%d requests changed Drive", n)
	}
	requireLostStaysOutOfDrive(t, env, as, local)
}

func TestRenameOrMoveInDriveOfAnEditedFileIsNoConflict(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Name, f.Parents = "b.odt", []string{env.Emu.Root()} })
	fstest.Poll(t, env)
	fstest.UploadAll(t, env)
	if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, local) || f.Name != "b.odt" {
		t.Fatalf("Drive holds %q with other bytes than the edit", f.Name)
	}
	if _, err := env.Resolve(fstest.LostDir); err == nil {
		t.Fatal("Lost and Found is there with nothing in it")
	}
}

func requireLostStaysOutOfDrive(t *testing.T, env *testenv.Env, as string, local []byte) {
	t.Helper()

	env.Restart()
	fstest.UploadAll(t, env)
	for _, f := range env.Emu.All() {
		if strings.Contains(f.Name, "conflict") || f.Name == drivekinds.LostName {
			t.Fatalf("%q went to Drive", f.Name)
		}
	}
	if got := fstest.ReadAll(t, env, fstest.LostDir+"/Reports/2026/"+as); !bytes.Equal(got, local) {
		t.Fatal("after a restart Lost and Found does not hold the local version")
	}
	if it := fstest.Item(t, env, fstest.LostDir+"/Reports/2026/"+as); !it.Lost {
		t.Fatal("the file in Lost and Found is not marked as living there")
	}
}
