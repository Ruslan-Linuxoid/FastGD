//go:build testhooks

package localedits_test

import (
	"bytes"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func writeUnsynced(t *testing.T, env *testenv.Env, content []byte, text string) {
	t.Helper()
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 1<<20, []byte(text))
	copy(content[1<<20:], text)
}

func TestAnUnsyncedSealedWriteAfterAnUnrecordedUploadReachesDrive(t *testing.T) {
	env := testenv.New(t)
	content := testenv.RandomBytes(3<<20, 85)
	key := fstest.SealedInDrive(t, env, content)
	env.Emu.Update(env.Emu.Root(), func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
	})
	env.Start()
	fstest.EditAt(t, env, content, "edit")
	env.FS.BeforeRecord(func() error { return errors.New("killed before the record") })
	fstest.SendOnce(env)
	if got := fstest.Opened(t, key, fstest.InDrive(t, env, "f.bin").Content); !bytes.Equal(got, content) {
		t.Fatal("scenario not built: Drive did not take the upload")
	}
	writeUnsynced(t, env, content, "EDIT")
	env.Restart()
	fstest.UploadAll(t, env)
	fstest.RequireNoConflict(t, env)
	if got := fstest.Opened(t, key, fstest.InDrive(t, env, "f.bin").Content); !bytes.Equal(got, content) {
		t.Fatal("Drive does not hold the seal of the write made before the kill")
	}
}

func TestAKillAfterTheRecordOfATracedUploadSealsTheNewBytes(t *testing.T) {
	env := testenv.New(t)
	content := testenv.RandomBytes(3<<20, 87)
	key := fstest.SealedInDrive(t, env, content)
	env.Emu.Update(env.Emu.Root(), func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
	})

	killed := &atomic.Bool{}
	sealed := env.Tune
	env.Tune = func(o *filesystem.Options) {
		sealed(o)
		o.Fault = func(at string) error {
			if at == "own upload recorded" && killed.CompareAndSwap(false, true) {
				return errors.New("killed")
			}
			return nil
		}
	}
	env.Start()
	fstest.EditAt(t, env, content, "edit")
	env.FS.BeforeRecord(func() error { return errors.New("killed before the record") })
	fstest.SendOnce(env)
	writeUnsynced(t, env, content, "EDIT")
	env.Restart()
	fstest.SendOnce(env)
	if !killed.Load() {
		t.Fatal("scenario not built: the start did not record the traced upload")
	}
	env.Restart()
	fstest.UploadAll(t, env)
	if got := fstest.Opened(t, key, fstest.InDrive(t, env, "f.bin").Content); !bytes.Equal(got, content) {
		t.Fatal("Drive does not hold the seal of the write made before the first kill")
	}
}
