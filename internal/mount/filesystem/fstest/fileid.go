//go:build testhooks

package fstest

import (
	"context"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func DrainIDs(t *testing.T, env *testenv.Env) {
	t.Helper()
	EmptyIDPool(t, env)
	env.Emu.SetOffline(true)
}

func EmptyIDPool(t *testing.T, env *testenv.Env) {
	t.Helper()
	tree := env.FS.Tree()
	if err := tree.DropIDs(func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if n, err := tree.PoolSize(); err != nil || n != 0 {
		t.Fatalf("the pool keeps %d fileIds (%v), want none", n, err)
	}
}

func AddIDs(t *testing.T, env *testenv.Env, n int) {
	t.Helper()
	ids, err := env.Drive.GenerateIDs(context.Background(), n)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.FS.Tree().AddIDs(ids); err != nil {
		t.Fatal(err)
	}
}
