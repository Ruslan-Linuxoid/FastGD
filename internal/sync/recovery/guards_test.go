//go:build testhooks

package recovery_test

import (
	"os"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestCacheDirectoryOfWiderRightsBecomesTheDaemonsAlone(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	if err := os.Chmod(env.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	env.Start()
	fi, err := os.Stat(env.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if mode := fi.Mode().Perm(); mode != 0o700 {
		t.Fatalf("after the start the cache directory has the rights %o, want 0700", mode)
	}
}
