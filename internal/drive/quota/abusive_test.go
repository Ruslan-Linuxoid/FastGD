//go:build testhooks

package quota_test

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

func TestFlaggedFileOfTheAccountReadsAndTakesEdits(t *testing.T) {
	t.Parallel()
	env, _, content := fstest.Flagged(t, false)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("the flagged file reads other bytes")
	}
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 100, []byte("edit"))
	env.FS.Files.Release(fh)
	fstest.UploadAll(t, env)
	want := bytes.Clone(content)
	copy(want[100:], "edit")
	if !bytes.Equal(fstest.InDrive(t, env, "f.bin").Content, want) {
		t.Fatal("the edit of the flagged file did not reach Drive")
	}
}

func TestFlaggedFileOfAnotherGetsNoAccess(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env, id, _ := fstest.Flagged(t, true)
		ino := env.MustResolve("f.bin").Ino
		fh, err := env.FS.Files.Open(context.Background(), ino, syscall.O_RDONLY)
		if err != nil {
			t.Fatal(err)
		}
		_, err = env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 4096))
		env.FS.Files.Release(fh)
		testenv.RequireErrno(t, err, syscall.EACCES)

		fstest.AtRest(t, env)
		env.Emu.ResetRequests()
		_, err = env.FS.Files.Open(context.Background(), ino, syscall.O_RDONLY)
		testenv.RequireErrno(t, err, syscall.EACCES)
		if n := len(env.Emu.Requests()); n != 0 {
			t.Fatalf("the open after the refusal went to Drive %d times", n)
		}
		st := fstest.ReadStatus(t, env)
		if st.AbuseRefused.IsZero() || st.AbusivePath != "My Drive/f.bin" {
			t.Fatalf("status tells the refusal at %v of %q", st.AbuseRefused, st.AbusivePath)
		}

		env.Emu.Update(id, func(f *driveemulator.File) { f.Abusive = false })
		fstest.Poll(t, env)
		if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, fstest.InDrive(t, env, "f.bin").Content) {
			t.Fatal("the file Drive no longer flags reads other bytes")
		}

		fstest.AtRest(t, env)
		if st := fstest.ReadStatus(t, env); !st.AbuseRefused.IsZero() {
			t.Fatalf("status still tells the refusal of %q", st.AbusivePath)
		}
	})
}
