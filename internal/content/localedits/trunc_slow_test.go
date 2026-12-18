//go:build testhooks

package localedits_test

import (
	"bytes"
	"context"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestACutFileWrittenSlowlySendsNoEmptyVersion(t *testing.T) {
	t.Parallel()
	for name, trunc := range map[string]bool{"O_TRUNC": true, "ftruncate": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := testenv.New(t)
			env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(64<<10, 580))
			env.Start()
			var fh uint64
			if trunc {
				fh = fstest.OpenWriter(t, env, "f.bin", syscall.O_TRUNC)
			} else {
				fh = fstest.OpenWriter(t, env, "f.bin", 0)
				if err := env.FS.Files.Truncate(context.Background(), env.MustResolve("f.bin").Ino, 0); err != nil {
					t.Fatal(err)
				}
			}
			pause(env)
			requireNotEmpty(t, env, "after the cut")
			content := testenv.RandomBytes(48<<10, 581)
			for off := 0; off < len(content); off += 16 << 10 {
				fstest.Write(t, env, fh, int64(off), content[off:off+16<<10])
				pause(env)
				requireNotEmpty(t, env, "while the file is written")
			}
			env.FS.Files.Release(fh)
			fstest.UploadAll(t, env)
			requireInDrive(t, env, content, "after the close")
		})
	}
}

func requireInDrive(t *testing.T, env *testenv.Env, want []byte, when string) {
	t.Helper()
	if got := fstest.InDrive(t, env, "f.bin").Content; !bytes.Equal(got, want) {
		t.Fatalf("%s Drive holds %d bytes, want %d", when, len(got), len(want))
	}
}

func requireNotEmpty(t *testing.T, env *testenv.Env, when string) {
	t.Helper()
	if f := fstest.InDrive(t, env, "f.bin"); len(f.Content) == 0 {
		t.Fatalf("%s Drive holds f.bin empty", when)
	}
}

func pause(env *testenv.Env) {
	env.Clock.Advance(time.Minute)
	env.FS.SyncOnce(context.Background())
}
