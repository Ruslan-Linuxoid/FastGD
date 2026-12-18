//go:build testhooks

package reseal_test

import (
	"context"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

const walkKey = "fastgdSealWalk"

func walkOf(env *testenv.Env, id string) string {
	f, _ := env.Emu.Get(id)
	return f.AppProperties[walkKey]
}

func TestTheMarkOfAWalkGoesOffAtItsEndThroughTheMount(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		path := filepath.Join(t.TempDir(), "seal.key")
		if err := encryption.Generate(path); err != nil {
			t.Fatal(err)
		}
		key, err := encryption.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		env.Tune = func(o *filesystem.Options) { o.Seal.Key = key }
		vault := env.Emu.Mkdir(env.Emu.Root(), "Vault")
		env.Emu.WriteFile(vault, "a.txt", []byte("open"))
		env.Start()
		fstest.Poll(t, env)
		if err := env.FS.SwitchSeal(vault, true); err != nil {
			t.Fatal(err)
		}
		if walkOf(env, vault) == "" {
			t.Fatal("scenario not built: the walk wrote no mark")
		}
		env.Clock.Advance(20 * time.Minute)
		env.FS.SyncOnce(context.Background())
		requireSealedInDrive(t, env, "Vault/a.txt")
		fstest.Poll(t, env)
		f, _ := env.Emu.Get(vault)
		if mark := f.AppProperties[walkKey]; mark != "" || f.AppProperties["fastgdSealFolder"] != "1" {
			t.Fatalf("after the walk the folder carries the mark of a walk %q, the mark to seal %q",
				mark, f.AppProperties["fastgdSealFolder"])
		}
	})
}
