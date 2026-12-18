//go:build testhooks

package fstest

import (
	"io/fs"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func Du(t *testing.T, env *testenv.Env) int64 {
	t.Helper()
	n, err := DuOf(env)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func DuOf(env *testenv.Env) (int64, error) {
	var n int64
	err := filepath.WalkDir(filesystem.ContentDir(env.Dir), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		var st syscall.Stat_t
		if err := syscall.Stat(p, &st); err != nil {
			return err
		}
		n += st.Blocks * 512
		return nil
	})
	return n, err
}

func Files(env *testenv.Env, count, size int) [][]byte {
	out := make([][]byte, count)
	for i := range out {
		out[i] = testenv.RandomBytes(size, uint64(200+i))
		env.Emu.WriteFile(env.Emu.Root(), "f"+string(rune('0'+i)), out[i])
	}
	return out
}

func Cached(t *testing.T, env *testenv.Env, path string) int64 {
	t.Helper()
	return CachedBytes(Pieces(t, env, path))
}

const EvictionTime = 11 * time.Second
