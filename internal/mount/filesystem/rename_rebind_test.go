//go:build testhooks

package filesystem_test

import (
	"slices"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAnItemPutIntoAFolderWhileItGetsAFileIDLiesInIt(t *testing.T) {
	t.Parallel()
	calls := map[string]func(env *testenv.Env, to uint64) error{
		"rename": func(env *testenv.Env, to uint64) error {
			return env.FS.Names.Rename(env.MustResolve("").Ino, "a", to, "x", 0)
		},
		"create": func(env *testenv.Env, to uint64) error {
			_, _, err := env.FS.Files.Create(to, "x", syscall.O_WRONLY)
			return err
		},
		"mkdir": func(env *testenv.Env, to uint64) error {
			_, err := env.FS.Files.Mkdir(to, "x")
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := testenv.New(t)
			env.Start()
			fstest.Mkdir(t, env, "", "to")
			fstest.Mkdir(t, env, "", "a")
			to := env.MustResolve("to").Ino
			given := false
			database.FailItemReads(env.FS.Store(), func(it stored.Item) error {
				if it.Ino != stored.Ino(to) || given {
					return nil
				}
				given = true
				if _, err := env.FS.GiveID(to); err != nil {
					t.Errorf("give a fileId to the folder: %v", err)
				}
				return nil
			})
			err := call(env, to)
			database.FailItemReads(env.FS.Store(), nil)
			if !given {
				t.Fatalf("scenario not built: %s did not read the folder it puts into", name)
			}
			if err != nil {
				t.Fatalf("%s into the folder: %v", name, err)
			}
			if got := env.Names("to"); !slices.Equal(got, []string{"x"}) {
				t.Fatalf("after %s the folder lists %q, want x", name, got)
			}
		})
	}
}

func TestARenameInAFolderThatGetsAFileIDKeepsTheFileInIt(t *testing.T) {
	t.Parallel()
	env := renamedWhileGiven(t, false)
	if _, err := env.Resolve("n3/n1"); err != nil {
		t.Fatalf("n3/n1 after the rename: %v", err)
	}
}

func TestARenameInAFolderThatGetsAFileIDUploadsTheFileInIt(t *testing.T) {
	t.Parallel()
	env := renamedWhileGiven(t, false)
	fstest.UploadAll(t, env)

	fstest.Poll(t, env)
	if n := fstest.LostFiles(t, env); n != 0 {
		t.Fatalf("Lost and Found holds %d files: %q", n, env.Names(fstest.LostTop))
	}
	fstest.InDrive(t, env, "n3", "n1")
}

func TestARenameOverAFileInAFolderThatGetsAFileIDReplacesIt(t *testing.T) {
	t.Parallel()
	env := renamedWhileGiven(t, true)
	if got := env.Names("n3"); !slices.Equal(got, []string{"n1"}) {
		t.Fatalf("after the rename n3 lists %q, want n1", got)
	}
}

func renamedWhileGiven(t *testing.T, over bool) *testenv.Env {
	t.Helper()
	env := testenv.New(t)
	env.Start()
	fstest.Mkdir(t, env, "", "n3")
	fstest.WriteFile(t, env, "n3", "n0", nil)
	if over {
		fstest.WriteFile(t, env, "n3", "n1", nil)
	}
	n3 := env.MustResolve("n3").Ino
	reads, given := 0, false
	database.FailItemReads(env.FS.Store(), func(it stored.Item) error {
		if it.Ino != stored.Ino(n3) || given {
			return nil
		}

		if reads++; reads < 2 {
			return nil
		}
		given = true
		if _, err := env.FS.GiveID(n3); err != nil {
			t.Errorf("give a fileId to the folder: %v", err)
		}
		return nil
	})
	err := env.FS.Names.Rename(n3, "n0", n3, "n1", 0)
	database.FailItemReads(env.FS.Store(), nil)
	if !given {
		t.Fatalf("scenario not built: rename read the folder %d times", reads)
	}
	if err != nil {
		t.Fatalf("rename n0 n1: %v", err)
	}
	return env
}
