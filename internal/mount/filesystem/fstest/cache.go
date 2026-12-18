//go:build testhooks

package fstest

import (
	"context"
	"fmt"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const (
	Kib = 1 << 10

	Mib = 1 << 20

	Big = 4 * Mib
)

func MediaRanges(env *testenv.Env) []string {
	var out []string
	for _, r := range env.Emu.Requests() {
		if r.Query.Get("alt") == "media" {
			out = append(out, r.Range)
		}
	}
	return out
}

func AtRest(t *testing.T, env *testenv.Env) {
	t.Helper()
	testenv.WaitUntil(t, func() bool { return env.FS.Downloading() == 0 })
}

func TryRead(env *testenv.Env, fh uint64, n int) ([]byte, error) {
	buf := make([]byte, n)
	got, err := env.FS.Files.Read(context.Background(), fh, 0, buf)
	if err != nil {
		return nil, fmt.Errorf("read %d at the start: %w", n, err)
	}
	return buf[:got], nil
}

func CachedBytes(ps []stored.Piece) int64 {
	var n int64
	for _, p := range ps {
		n += p.Len
	}
	return n
}

func Pieces(t *testing.T, env *testenv.Env, path string) []stored.Piece {
	t.Helper()
	ps, err := env.FS.Store().Content().Pieces(stored.Ino(env.MustResolve(path).Ino))
	if err != nil {
		t.Fatal(err)
	}
	return ps
}
