//go:build testhooks

package fstest

import (
	"bytes"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func EditedFromDrive(t *testing.T, env *testenv.Env, size int, off int64, seed uint64) []byte {
	t.Helper()
	content := testenv.RandomBytes(size, seed)
	env.Emu.WriteFile(env.Emu.Root(), "f.bin", content)
	env.Start()
	ChangedUnfetched(t, env)
	patch := testenv.RandomBytes(4096, seed+1)
	fh := OpenWriter(t, env, "f.bin", 0)
	Write(t, env, fh, off, patch)
	env.FS.Files.Release(fh)
	copy(content[off:], patch)
	env.Emu.ResetRequests()
	return content
}

func RequireWholeOffline(t *testing.T, env *testenv.Env, want []byte) {
	t.Helper()
	env.Emu.SetOffline(true)
	defer env.Emu.SetOffline(false)
	if got := ReadAll(t, env, "f.bin"); !bytes.Equal(got, want) {
		t.Fatal("with Drive unreachable the edited file does not read as its Drive version with the edit")
	}
}
