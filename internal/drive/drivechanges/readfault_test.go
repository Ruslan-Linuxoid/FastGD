//go:build testhooks

package drivechanges_test

import (
	"bytes"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestPollThatCannotReadAnItemGoesAgain(t *testing.T) {
	t.Parallel()
	env, content := fstest.FromDrive(t, 64<<10, 1520)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("scenario not built: the file does not read")
	}
	id, ino := fstest.Item(t, env, "f.bin").ID, fstest.Item(t, env, "f.bin").Ino

	if err := env.FS.CheckCache(t.Context(), fstest.Item(t, env, "f.bin").Item); err != nil {
		t.Fatal(err)
	}
	theirs := testenv.RandomBytes(64<<10, 1521)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })

	fstest.FailReads(env, ino, "internal/content/localedits.dropCached", 1)()

	if _, err := env.FS.Store().ByIno(ino); err != nil {
		t.Fatal(err)
	}
	token, _, _ := env.FS.Store().GetState(statekeys.ChangesToken)
	if err := env.FS.PollChanges(t.Context()); err == nil {
		t.Fatal("a poll that could not read the item went through")
	}
	if now, _, _ := env.FS.Store().GetState(statekeys.ChangesToken); now != token {
		t.Fatal("a poll that failed moved the token on")
	}
	if it := fstest.Item(t, env, "f.bin"); it.MD5 == fstest.Md5Of(theirs) {
		t.Fatal("a poll that failed recorded the new version")
	}
	fstest.Poll(t, env)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, theirs) {
		t.Fatal("after the poll that went again the file does not read as the new version")
	}
}
