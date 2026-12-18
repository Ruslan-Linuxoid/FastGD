//go:build testhooks

package localedits_test

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestFileNotTakenUpAtAStartGoesUpWhole(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	written := testenv.RandomBytes(100000, 880)
	fstest.WriteFile(t, env, "", "f.bin", written)
	id := fstest.Item(t, env, "f.bin").ID
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil

	more := testenv.RandomBytes(50000, 881)
	appendBehindTheDatabase(t, env, id, more)
	want := append(append([]byte(nil), written...), more...)
	var failing atomic.Bool
	failing.Store(true)
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(step string) error {
			if step == localedits.StepSize && failing.Load() {
				return syscall.EMFILE
			}
			return nil
		}
	}
	if _, err := env.Open(); err != nil {
		t.Fatalf("the start fails for one file: %v", err)
	}
	fstest.Rounds(env, 2)
	requireNotUploadedAndFailing(t, env)

	_, err := env.FS.Files.Open(context.Background(), env.MustResolve("f.bin").Ino, syscall.O_RDWR)
	testenv.RequireErrno(t, err, syscall.EIO)
	failing.Store(false)
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, want) {
		t.Fatalf("Drive holds %d bytes, want the %d on the disk", len(f.Content), len(want))
	}
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, want) {
		t.Fatal("the file reads different from what the disk held")
	}
}

func TestDatabaseFailureWhileAFileIsTakenUpStopsTheStart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	want := fstest.EditedFromDrive(t, env, 256<<10, 8192, 885)
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	fail := true
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(step string) error {
			if step == localedits.StepResume && fail {
				return errors.New("the database cannot be read")
			}
			return nil
		}
	}
	if _, err := env.Open(); err == nil {
		t.Fatal("the start went on after the database failed")
	}
	fail = false
	if _, err := env.Open(); err != nil {
		t.Fatal(err)
	}
	env.FS.FillBases(context.Background())
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, want) {
		t.Fatal("Drive holds other content than the Drive version with the edit")
	}
}

func TestFileIDGivenBeforeAKillIsFinishedAtTheStart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.DrainIDs(t, env)
	fstest.WriteFile(t, env, "", "f.txt", []byte("made without a fileId"))
	key := fstest.Item(t, env, "f.txt").ID
	if !drivekinds.IsLocalKey(key) {
		t.Fatalf("scenario not built: the file has the fileId %q", key)
	}
	env.Emu.SetOffline(false)
	id := giveFileIDAndClose(t, env)
	rebindAsAKillLeftIt(t, env, key, id)
	env.Start()
	requireFileIDFinishedAtStart(t, env, key, id)
}
