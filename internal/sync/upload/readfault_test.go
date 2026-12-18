//go:build testhooks

package upload_test

import (
	"net/http"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestRoundThatCannotReadAnItemAgainUndoesNothing(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	bad := testenv.RandomBytes(5000, 1522)
	fstest.WriteFile(t, env, "", "bad.txt", bad)
	arm := fstest.FailReads(env, stored.Ino(env.MustResolve("bad.txt").Ino), "", 1)
	env.Emu.SetUploadFault(func(name string) int {
		if name != "bad.txt" {
			return 0
		}
		arm()
		return http.StatusForbidden
	})
	fstest.Rounds(env, 1)
	if names := env.Names(""); len(names) != 1 || names[0] != "bad.txt" {
		t.Fatalf("after a round that could not read the file the root holds %q, want it in place", names)
	}
	if len(env.Logs("nothing is undone now")) == 0 {
		t.Fatal("the log does not tell that nothing is undone")
	}
	database.FailItemReads(env.FS.Store(), nil)
	fstest.Rounds(env, 2)
	fstest.RequireShelved(t, env, "", "bad", ".txt", bad)
}
