//go:build testhooks

package linkspeed_test

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestTheDownloadCapBoundsTheWindow(t *testing.T) {
	env := testenv.New(t)
	env.SetSpeed(driveapi.Speed{Download: 256 * fstest.Kib})
	env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(160*fstest.Kib, 306))
	env.Start()

	fstest.ReadAll(t, env, "f.bin")
	if c := env.FS.WindowCap(); c != 2*fstest.Mib {
		t.Fatalf("with downloads held to 256 KiB/s the window cap is %d, want 2 MiB", c)
	}
}

func TestTheUploadCapBoundsTheChunk(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.TransferTime = time.Second
		env.SetSpeed(driveapi.Speed{Upload: 3 * fstest.Mib / 2})
		fstest.SmallSessions(env)
		env.Start()

		env.FS.SeedUploadSpeed(64 * fstest.Mib)
		fstest.WriteFile(t, env, "", "f.bin", testenv.RandomBytes(fstest.SessionFrom+8*fstest.Mib, 307))
		for _, n := range fstest.ChunksUpTo(t, env, fstest.Mib) {
			if n != fstest.Mib {
				t.Fatalf("a chunk of %d bytes with uploads held to 1.5 MiB/s, want 1 MiB", n)
			}
		}
	})
}
