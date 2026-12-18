//go:build testhooks

package upload_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func uploadedUnrecorded(t *testing.T, fails int) (*testenv.Env, []byte) {
	t.Helper()
	env, content := fstest.FromDrive(t, 3<<20, 600)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 1<<20, []byte("edit"))
	env.FS.Files.Release(fh)
	copy(content[1<<20:], "edit")
	env.FS.BeforeRecord(func() error {
		if fails > 0 {
			fails--
			return errors.New("the database is busy")
		}
		return nil
	})
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, content) {
		t.Fatal("scenario not built: Drive did not take the upload")
	}
	if it := fstest.Item(t, env, "f.bin"); !it.Dirty {
		t.Fatal("scenario not built: the database recorded the upload")
	}
	env.Emu.ResetRequests()
	return env, content
}

func TestUploadNotRecordedBeforeARestartIsKnownAfterIt(t *testing.T) {
	t.Parallel()
	env, content := uploadedUnrecorded(t, 1000)
	env.Restart()
	fstest.UploadAll(t, env)
	it := fstest.Item(t, env, "f.bin")
	if it.Dirty || it.LastError != "" || it.Base != 0 || it.MD5 != fstest.Md5Of(content) {
		t.Fatalf("after the restart the file is dirty %v, base %d, error %q", it.Dirty, it.Base, it.LastError)
	}
	if u := fstest.UploadsSeen(t, env); u.Simple != 0 {
		t.Fatalf("the content Drive had already went up %d times more", u.Simple)
	}
	fstest.RequireNoLost(t, env)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("the file reads different")
	}
}

func TestForeignVersionAfterAnUploadNotRecordedIsAConflict(t *testing.T) {
	t.Parallel()
	env, content := uploadedUnrecorded(t, 1)
	id := fstest.Item(t, env, "f.bin").ID
	theirs := testenv.RandomBytes(5000, 601)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	fstest.Poll(t, env)
	fstest.UploadAll(t, env)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, theirs) {
		t.Fatal("the file does not read as the newer version of Drive")
	}
	if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, theirs) {
		t.Fatal("Drive's newer version changed")
	}
	fstest.RequireShelved(t, env, "", "f", ".bin", content)
}
