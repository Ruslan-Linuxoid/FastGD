//go:build testhooks

package fstest

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func RequireSaved(t *testing.T, env *testenv.Env, id, name, content string, revisions int) {
	t.Helper()
	f, ok := env.Emu.Get(id)
	if !ok || f.Trashed || f.Name != name || string(f.Content) != content {
		t.Fatalf("Drive holds %q named %q (there %v, trashed %v), want %q named %q", f.Content, f.Name, ok, f.Trashed,
			content, name)
	}
	if got := len(env.Emu.Revisions(id)); got != revisions {
		t.Fatalf("the file has %d revisions in Drive, want %d", got, revisions)
	}
	for _, f := range env.Emu.All() {
		if f.Trashed {
			t.Fatalf("Drive's trash holds %q", f.Name)
		}
	}
}
