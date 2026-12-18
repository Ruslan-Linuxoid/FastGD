//go:build testhooks

package upload_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAWriteAfterAnUnrecordedUploadAndARestartIsNoConflict(t *testing.T) {
	env, content := fstest.FromDrive(t, 3<<20, 79)
	fstest.EditAt(t, env, content, "edit")
	env.FS.BeforeRecord(func() error { return errors.New("killed before the record") })
	fstest.SendOnce(env)
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, content) {
		t.Fatal("scenario not built: Drive did not take the upload")
	}
	env.Restart()
	fstest.EditAt(t, env, content, "EDIT")
	fstest.UploadAll(t, env)
	fstest.RequireNoConflict(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, content) {
		t.Fatal("Drive does not hold the last write")
	}
}

func TestAnUploadWhoseAnswerWasLostIsTheFilesOwnAfterARestart(t *testing.T) {
	env, content := fstest.FromDrive(t, 3<<20, 81)
	fstest.EditAt(t, env, content, "edit")
	env.Emu.Uploads.LoseUploadAnswers(1)
	fstest.SendOnce(env)
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, content) {
		t.Fatal("scenario not built: Drive did not take the upload")
	}
	env.Restart()
	fstest.EditAt(t, env, content, "EDIT")
	fstest.UploadAll(t, env)
	fstest.RequireNoConflict(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, content) {
		t.Fatal("Drive does not hold the last write")
	}
}

func TestASealedWriteAfterAnUnrecordedUploadAndARestartIsNoConflict(t *testing.T) {
	env := testenv.New(t)
	content := testenv.RandomBytes(3<<20, 83)
	key := fstest.SealedInDrive(t, env, content)
	env.Emu.Update(env.Emu.Root(), func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
	})
	env.Start()
	fstest.EditAt(t, env, content, "edit")
	env.FS.BeforeRecord(func() error { return errors.New("killed before the record") })
	fstest.SendOnce(env)
	env.Restart()
	fstest.EditAt(t, env, content, "EDIT")
	fstest.UploadAll(t, env)
	fstest.RequireNoConflict(t, env)
	if got := fstest.Opened(t, key, fstest.InDrive(t, env, "f.bin").Content); !bytes.Equal(got, content) {
		t.Fatal("Drive does not hold the seal of the last write")
	}
}
