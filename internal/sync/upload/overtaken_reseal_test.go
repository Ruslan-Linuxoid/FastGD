//go:build testhooks

package upload_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestASealFromElsewhereOvertakingTheSameSealingKeepsOneRevision(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		key := keyOf(t, env)
		vault := env.Emu.Mkdir(env.Emu.Root(), "Vault")
		env.Emu.Update(vault, func(f *driveemulator.File) {
			f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
		})
		env.Start()
		fstest.Poll(t, env)
		secret := []byte("open in a folder marked to seal, as the web interface leaves it")
		id := env.Emu.WriteFile(vault, "s.txt", secret)
		fstest.Poll(t, env)
		overtake(t, env, func() { sealedBy(t, env, key, id, secret) })
		if n := len(env.Emu.Revisions(id)); n != 1 {
			t.Fatalf("Drive keeps %d revisions of the file, want the sealing alone", n)
		}
		if fstest.HasLost(env) {
			t.Fatal("Lost and Found keeps a copy of a sealing")
		}
	})
}
