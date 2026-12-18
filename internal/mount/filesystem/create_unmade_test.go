package filesystem_test

import (
	"os"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

func TestACreateThatFailsLeavesNoFile(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	root := env.MustResolve("").Ino
	content := recovery.ContentDir(env.Dir)
	if err := os.Chmod(content, 0o500); err != nil {
		t.Fatal(err)
	}
	_, _, err := env.FS.Files.Create(root, "a.txt", syscall.O_WRONLY)
	if err := os.Chmod(content, 0o700); err != nil {
		t.Fatal(err)
	}
	testenv.RequireErrno(t, err, syscall.EIO)
	if got := env.Names(""); len(got) != 0 {
		t.Fatalf("after the failed create the root lists %q", got)
	}
	if _, _, err := env.FS.Files.Create(root, "a.txt", syscall.O_WRONLY); err != nil {
		t.Fatalf("the name of the failed create stays taken: %v", err)
	}
}
