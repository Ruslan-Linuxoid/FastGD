//go:build testhooks

package filesystem_test

import (
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestTheFixedPlacesOfTheMountRefuseChanges(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.WriteFile(env.Emu.Root(), "a.txt", []byte("a"))
	env.Emu.AddSharedDrive("Team")
	env.Start()
	for _, dir := range []string{"/", "/Shared with me", "/Shared drives"} {
		p := env.MustResolve(dir).Ino
		_, _, err := env.FS.Files.Create(p, "new.txt", 0)
		testenv.RequireErrno(t, err, syscall.EPERM)
		_, err = env.FS.Files.Mkdir(p, "new")
		testenv.RequireErrno(t, err, syscall.EPERM)
		err = env.FS.Names.Rename(env.MustResolve("").Ino, "a.txt", p, "a.txt", 0)
		testenv.RequireErrno(t, err, syscall.EPERM)
	}
	top := env.MustResolve("/").Ino
	testenv.RequireErrno(t, env.FS.Names.Rmdir(top, "My Drive"), syscall.EPERM)
	testenv.RequireErrno(t, env.FS.Names.Rename(top, "My Drive", top, "Mine", 0), syscall.EPERM)
	drives := env.MustResolve("/Shared drives").Ino
	testenv.RequireErrno(t, env.FS.Names.Rmdir(drives, "Team"), syscall.EPERM)
	testenv.RequireErrno(t, env.FS.Names.Rename(drives, "Team", env.MustResolve("").Ino, "Team", 0), syscall.EPERM)
	for _, path := range []string{"a.txt", "/Shared drives/Team"} {
		if _, err := env.Resolve(path); err != nil {
			t.Fatalf("after the refused changes %s is gone: %v", path, err)
		}
	}
}
