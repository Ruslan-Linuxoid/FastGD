//go:build testhooks

package fstest

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func Unlink(t *testing.T, env *testenv.Env, dir, name string) {
	t.Helper()
	if err := env.FS.Names.Unlink(env.MustResolve(dir).Ino, name); err != nil {
		t.Fatalf("unlink %s/%s: %v", dir, name, err)
	}
}
