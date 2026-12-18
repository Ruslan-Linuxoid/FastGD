//go:build testhooks

package quota_test

import (
	"context"
	"errors"
	"math"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestFolderLimitsGiveENOSPC(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Tune = func(o *filesystem.Options) { o.Limits.MaxChildren, o.Limits.MaxDepth = 3, 3 }
	env.Start()
	fstest.Mkdir(t, env, "", "full")
	requireFullFolderRefuses(t, env)
	requireDepthLimitRefuses(t, env)
	requireRefusedItemsStayOutOfDrive(t, env)
}

func TestAnswerWithSomethingElseForAFileIDIsRefused(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.Uploads.GiveIDs("ab/../../../x")
	if ids, err := env.Drive.GenerateIDs(context.Background(), 3); !errors.Is(err, driveerrors.ErrBadID) {
		t.Fatalf("generateIds with a path for an id gave %q, %v", ids, err)
	}
	env.Emu.Put(driveemulator.File{ID: "../outside", Name: "evil.txt", Parents: []string{env.Emu.Root()}})
	if _, err := env.Open(); !errors.Is(err, driveerrors.ErrBadID) {
		t.Fatalf("a listing with a path for an id ended with %v", err)
	}
}

func requireFullFolderRefuses(t *testing.T, env *testenv.Env) {
	t.Helper()
	for _, name := range []string{"a", "b", "c"} {
		fstest.WriteFile(t, env, "full", name, []byte(name))
	}
	env.Emu.ResetRequests()
	full := env.MustResolve("full").Ino
	if _, _, err := env.FS.Files.Create(full, "d", syscall.O_WRONLY); err != syscall.ENOSPC {
		t.Fatalf("a create in a full folder got %v, want ENOSPC", err)
	}
	if _, err := env.FS.Files.Mkdir(full, "d"); err != syscall.ENOSPC {
		t.Fatalf("a mkdir in a full folder got %v, want ENOSPC", err)
	}
	fstest.WriteFile(t, env, "", "loose", []byte("x"))
	if err := env.FS.Names.Rename(env.MustResolve("").Ino, "loose", full, "loose", 0); err != syscall.ENOSPC {
		t.Fatalf("a move into a full folder got %v, want ENOSPC", err)
	}
	if len(env.Logs("holds no more items")) == 0 {
		t.Fatal("the reason is not in the log")
	}
}

func requireDepthLimitRefuses(t *testing.T, env *testenv.Env) {
	t.Helper()
	fstest.Mkdir(t, env, "", "x")
	fstest.Mkdir(t, env, "x", "y")
	fstest.Mkdir(t, env, "x/y", "z")
	if _, err := env.FS.Files.Mkdir(env.MustResolve("x/y/z").Ino, "deep"); err != syscall.ENOSPC {
		t.Fatalf("a folder past the depth got %v, want ENOSPC", err)
	}
	fstest.Mkdir(t, env, "", "p")
	fstest.Mkdir(t, env, "p", "q")
	if err := env.FS.Names.Rename(env.MustResolve("").Ino, "p", env.MustResolve("x/y").Ino, "p",
		0); err != syscall.ENOSPC {
		t.Fatalf("a move of a folder tree past the depth got %v, want ENOSPC", err)
	}
}

func requireRefusedItemsStayOutOfDrive(t *testing.T, env *testenv.Env) {
	t.Helper()
	fstest.UploadAll(t, env)
	for _, f := range env.Emu.All() {
		if f.Name == "d" || f.Name == "deep" {
			t.Fatalf("the refused item %q went to Drive", f.Name)
		}
	}
	if _, ok := env.Emu.ByPath("full", "loose"); ok {
		t.Fatal("the file whose move into the full folder was refused lies there in Drive")
	}

	fstest.InDrive(t, env, "p", "q")
	if f, _ := env.Emu.Get(fstest.Item(t, env, "p").ID); len(f.Parents) != 1 || f.Parents[0] != env.Emu.Root() {
		t.Fatalf("the folder whose move was refused lies under %v in Drive", f.Parents)
	}
}

func TestATimeOutOfRangeTakesTheBound(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	far := time.Date(60056, 5, 28, 5, 36, 10, 0, time.UTC)
	env.Emu.Put(driveemulator.File{ID: "farfuture1", Name: "far.txt", Parents: []string{env.Emu.Root()}, Modified: far,
		Content: []byte("far")})
	env.Start()
	a, err := env.Resolve("far.txt")
	if err != nil {
		t.Fatalf("a file of the year 60056 is not in the mount: %v", err)
	}
	if want := time.Unix(0, math.MaxInt64); !a.Mtime.Equal(want) {
		t.Fatalf("the file of the year 60056 shows the time %v, want the bound %v", a.Mtime, want)
	}
}
