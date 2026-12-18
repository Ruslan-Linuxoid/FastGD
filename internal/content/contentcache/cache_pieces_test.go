//go:build testhooks

package contentcache_test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestCacheCountsByTheUnitOfHolesItFinds(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		content := testenv.RandomBytes(256*fstest.Kib, 40)
		env.Emu.WriteFile(env.Emu.Root(), "f.bin", content)
		env.Start()
		if got := sparse.HoleUnit(); got != 4096 {
			t.Fatalf("the cache counts by %d bytes, want 4096", got)
		}
		if len(env.Logs("keeps the holes of a file by 4 KiB")) == 0 {
			t.Fatal("the log does not tell the unit of holes")
		}
		fstest.ReadAll(t, env, "f.bin")
		fstest.AtRest(t, env)
		if fstest.Cached(t, env, "f.bin") != 256*fstest.Kib {
			t.Fatal("scenario not built: the file is not cached whole")
		}
		if err := env.FS.Close(); err != nil {
			t.Fatal(err)
		}
		env.FS = nil

		if err := fstest.ExecSQL(filepath.Join(env.Dir, "meta.db"),
			`UPDATE state SET value = '65536' WHERE key = 'hole_unit'`); err != nil {
			t.Fatal(err)
		}
		env.Start()
		if n := fstest.Cached(t, env, "f.bin"); n != 0 {
			t.Fatalf("after a change of the unit %d bytes of the file are still recorded as cached", n)
		}
		if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
			t.Fatal("the file reads different after its cache was dropped")
		}

		fstest.AtRest(t, env)
		env.Restart()
		if n := fstest.Cached(t, env, "f.bin"); n != 256*fstest.Kib {
			t.Fatalf("a start with the same unit left %d bytes of the file cached", n)
		}
	})
}
