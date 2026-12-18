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

func TestASessionKilledBeforeItsRecordIsTheFilesOwnAfterARestart(t *testing.T) {
	env := testenv.New(t)
	fstest.SmallSessions(env)
	content := fstest.StartWith(env, 3<<20, 89)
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

func TestASealedUploadWhoseAnswerWasLostIsTheFilesOwnAfterARestart(t *testing.T) {
	env := testenv.New(t)
	content := testenv.RandomBytes(3<<20, 91)
	key := fstest.SealedInDrive(t, env, content)
	env.Emu.Update(env.Emu.Root(), func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
	})
	env.Start()
	fstest.EditAt(t, env, content, "edit")
	env.Emu.Uploads.LoseUploadAnswers(1)
	fstest.SendOnce(env)
	env.Restart()
	fstest.SendOnce(env)
	if it := fstest.Item(t, env, "f.bin"); it.OpenMD5 != fstest.Md5Of(content) {
		t.Fatalf("the file recorded its own upload with the open md5 %q, want that of its content", it.OpenMD5)
	}
	fstest.EditAt(t, env, content, "EDIT")
	fstest.UploadAll(t, env)
	fstest.RequireNoConflict(t, env)
	if got := fstest.Opened(t, key, fstest.InDrive(t, env, "f.bin").Content); !bytes.Equal(got, content) {
		t.Fatal("Drive does not hold the seal of the last write")
	}
}
