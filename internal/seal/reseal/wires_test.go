//go:build testhooks

package reseal_test

import (
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/reseal"
)

func TestAVersionFromDriveIsSealedAnewWithinTheSpreadTheDaemonIsTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const over = 24 * time.Hour
		env := testenv.New(t)
		path := filepath.Join(t.TempDir(), "seal.key")
		if err := encryption.Generate(path); err != nil {
			t.Fatal(err)
		}
		key, err := encryption.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		env.Emu.Update(env.Emu.Root(), func(f *driveemulator.File) {
			f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
		})
		env.Tune = func(o *filesystem.Options) { o.Seal.Key, o.Tune.ResealSpread = key, over }
		env.Start()
		fstest.Poll(t, env)
		env.Emu.WriteFile(env.Emu.Root(), "w.txt", []byte("from the web"))
		fstest.Poll(t, env)
		it, now := fstest.Item(t, env, "w.txt"), env.Clock.Now()
		delay, err := reseal.SendDelay(env.FS.Store(), it.ID, over)
		if err != nil {
			t.Fatal(err)
		}
		want := now.Add(delay)
		if !it.ResealOnly || it.UploadAfter.Sub(want).Abs() > time.Second {
			t.Fatalf("the version from Drive is reseal alone %v, due %v, want due %v in the spread of %v", it.ResealOnly,
				it.UploadAfter, want, over)
		}
	})
}
