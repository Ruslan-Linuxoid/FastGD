//go:build testhooks

package localedits_test

import (
	"net/http"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestUndoThatCannotReadAWaitingChangeGoesAgain(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Emu.WriteFile(env.Emu.Root(), "new.txt", []byte("new"))
		dst := env.Emu.WriteFile(env.Emu.Root(), "old.txt", []byte("old"))
		env.Start()
		fstest.ReadClosed(t, env, "new.txt")

		ino := stored.Ino(env.MustResolve("old.txt").Ino)
		fstest.Rename(t, env, "", "new.txt", "", "old.txt")
		arm := fstest.FailReads(env, ino, "", 1)
		env.Emu.SetUploadFault(func(string) int {
			arm()
			return http.StatusForbidden
		})
		fstest.Rounds(env, 1)

		fstest.Rounds(env, 3)
		if f, _ := env.Emu.Get(dst); f.Trashed || string(f.Content) != "old" {
			t.Fatalf("the file saved over is in Drive's trash %v with %q", f.Trashed, f.Content)
		}
		if got := fstest.ReadAll(t, env, "old.txt"); string(got) != "old" {
			t.Fatalf("the file saved over reads %q, want it back", got)
		}
		if len(env.Logs("read a change that waited for one Drive does not take")) == 0 {
			t.Fatal("the log does not tell of the read that failed")
		}
	})
}
