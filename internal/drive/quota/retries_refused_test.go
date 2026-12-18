//go:build testhooks

package quota_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func requireSignInNeededShown(t *testing.T, env *testenv.Env) {
	t.Helper()
	if since, needed := fstest.LoginNeeded(t, env.FS); !needed {
		t.Fatalf("status does not tell that a sign-in is needed: %v", since)
	}
	if len(env.Logs("signs in again")) != 1 {
		t.Fatalf("the log tells of the sign-in %d times, want once", len(env.Logs("signs in again")))
	}
}

func TestExpiredSignInUndoesNothing(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.WriteFile(t, env, "", "mine.txt", []byte("mine"))
	env.Emu.Limits.FailRequests(1000000, http.StatusUnauthorized, "authError", 0)
	fstest.Rounds(env, 12)
	if it := fstest.Item(t, env, "mine.txt"); !it.Dirty || !strings.Contains(it.LastError, "401") {
		t.Fatalf("without a sign-in the file is dirty %v with the error %q", it.Dirty, it.LastError)
	}
	fstest.RequireNoLost(t, env)
	if _, needed := fstest.LoginNeeded(t, env.FS); needed {
		t.Fatal("a 401 of Drive alone is told as a refusal of the sign-in")
	}
	env.FS.SignedOut(fmt.Errorf("%w: invalid_grant", driveerrors.ErrLoginExpired))
	requireSignInNeededShown(t, env)

	env.Restart()
	if _, needed := fstest.LoginNeeded(t, env.FS); !needed {
		t.Fatal("after a restart status no longer tells that a sign-in is needed")
	}
	env.Emu.Limits.FailRequests(0, 0, "", 0)

	if err := env.FS.PollChanges(context.Background()); err != nil {
		t.Fatal(err)
	}
	env.FS.SyncOnce(context.Background())
	if f := fstest.InDrive(t, env, "mine.txt"); string(f.Content) != "mine" {
		t.Fatalf("after the sign-in Drive holds %q", f.Content)
	}
	fstest.RequireNoLost(t, env)
	if _, needed := fstest.LoginNeeded(t, env.FS); needed {
		t.Fatal("status still tells that a sign-in is needed")
	}
}
