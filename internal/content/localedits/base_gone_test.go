//go:build testhooks

package localedits_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestEditWithoutItsBaseOfAFileDeletedForGoodIsDropped(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	fstest.EditedFromDrive(t, env, 256<<10, 8192, 336)
	id := fstest.Item(t, env, "f.bin").ID
	ino := env.MustResolve("f.bin").Ino
	env.Emu.Delete(id)
	fstest.Poll(t, env)
	fstest.UploadAll(t, env)
	if names := env.Names(""); len(names) != 0 {
		t.Fatalf("the root holds %q, want nothing: neither the file nor Lost and Found", names)
	}
	if _, err := env.FS.Store().ByIno(stored.Ino(ino)); err == nil {
		t.Fatal("the row of the file is still there")
	}
	if len(env.Logs("f.bin")) == 0 || len(env.Logs("deleted in Drive for good")) == 0 {
		t.Fatal("the log does not tell of the edit that was dropped, with its path and why")
	}
	if n := fstest.WritesToDrive(env); n != 0 {
		t.Fatalf("%d requests changed Drive", n)
	}
}

func TestRevisionDriveDeletedMovesTheLocalVersionToLostAndFound(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	fstest.EditedFromDrive(t, env, 256<<10, 8192, 340)
	id := fstest.Item(t, env, "f.bin").ID
	base := fstest.InDrive(t, env, "f.bin").HeadRevision
	changed := testenv.RandomBytes(256<<10, 342)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = changed })
	env.Emu.Items.DeleteRevision(id, base)
	env.FS.FillBases(context.Background())
	if len(env.Logs("Drive deleted revision "+base)) == 0 {
		t.Fatal("the log does not tell that Drive deleted the revision")
	}
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	if it := fstest.Item(t, env, "f.bin"); it.Dirty {
		t.Fatal("the file with its base lost stays changed here")
	}
	moved := env.Logs("Drive does not give the parts of its version that a file changed here lacks")
	if len(moved) != 1 || !strings.Contains(moved[0], "Drive deleted revision "+base) {
		t.Fatalf("the log tells of the move to Lost and Found %q, want once with the reason", moved)
	}
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, changed) {
		t.Fatal("a file with a part of its base lost went to Drive")
	}

	env.Emu.ResetRequests()
	env.Clock.Advance(time.Hour)
	env.FS.FillBases(context.Background())
	if n := len(env.Emu.Requests()); n != 0 {
		t.Fatalf("%d more requests for a base Drive gives no more", n)
	}
}
