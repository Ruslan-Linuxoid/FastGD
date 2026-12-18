//go:build testhooks

package contentcache_test

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func holds(t *testing.T, env *testenv.Env, path string, off, n int64) bool {
	t.Helper()
	for pos := off; pos < off+n; {
		next := pos
		for _, p := range fstest.Pieces(t, env, path) {
			if p.Off <= pos && pos < p.Off+p.Len {
				next = p.Off + p.Len
			}
		}
		if next == pos {
			return false
		}
		pos = next
	}
	return true
}

func TestFailedPrefetchGoesAgainThroughTheMount(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		content := testenv.RandomBytes(fstest.Big, 95)
		env.Emu.WriteFile(env.Emu.Root(), "f.bin", content)
		env.Start()
		fh := fstest.OpenFile(t, env, "f.bin")
		defer env.FS.Files.Release(fh)

		fstest.MustRead(t, env, fh, 0, 16*fstest.Kib)
		fstest.MustRead(t, env, fh, 16*fstest.Kib, 16*fstest.Kib)
		testenv.WaitUntil(t, func() bool { return holds(t, env, "f.bin", 0, 48*fstest.Kib) })

		env.Emu.Limits.FailRequests(1<<20, 503, "backendError", 0)
		fstest.MustRead(t, env, fh, 32*fstest.Kib, 16*fstest.Kib)
		fstest.TickBothClocks(env, 5*time.Second)
		if holds(t, env, "f.bin", 48*fstest.Kib, 64*fstest.Kib) {
			t.Fatal("scenario not built: the prefetch came while Drive failed")
		}
		env.Emu.Limits.FailRequests(0, 0, "", 0)
		fstest.TickBothClocks(env, 10*time.Second)
		if !holds(t, env, "f.bin", 48*fstest.Kib, 64*fstest.Kib) {
			t.Fatalf("the prefetch Drive failed did not go again: %v", fstest.Pieces(t, env, "f.bin"))
		}
	})
}
