//go:build testhooks

package filesystem_test

import (
	"errors"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/shownnames"
)

func TestANameTooLongIsRefusedByTheCallsThatFindByName(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.Mkdir(t, env, "", "d")
	d := env.MustResolve("d").Ino
	long := strings.Repeat("x", shownnames.MaxName+1)
	calls := map[string]func() error{
		"lookup": func() error { _, err := env.FS.Nodes.Lookup(d, long); return err },
		"unlink": func() error { return env.FS.Names.Unlink(d, long) },
		"rmdir":  func() error { return env.FS.Names.Rmdir(d, long) },
		"rename": func() error { return env.FS.Names.Rename(d, long, d, "short", 0) },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, syscall.ENAMETOOLONG) {
			t.Errorf("%s of a name too long: %v, want %v", name, err, syscall.ENAMETOOLONG)
		}
	}
}
