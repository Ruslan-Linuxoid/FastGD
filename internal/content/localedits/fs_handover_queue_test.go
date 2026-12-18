//go:build testhooks

package localedits_test

import (
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func TestAWalkGoesThroughAFileDownloadedInTheMiddleOfAPiece(t *testing.T) {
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
		const size = 4 << 20
		env.Emu.WriteFile(env.Emu.Mkdir(env.Emu.Root(), "A"), "a.bin", testenv.RandomBytes(size, 1951))
		env.Start()
		fstest.Poll(t, env)
		a := fstest.Item(t, env, "A")
		env.Emu.Media.SetMediaRate(256 << 10)
		fh := fstest.OpenFile(t, env, "A/a.bin")
		read := make(chan struct{})
		go func() {
			defer close(read)
			_, _ = fstest.TryRead(env, fh, size)
		}()

		synctest.Wait()
		if err := env.FS.SwitchSeal(a.ID, true); err != nil {
			t.Fatal(err)
		}

		<-read
		env.FS.Files.Release(fh)
		if it := fstest.Item(t, env, "A/a.bin"); !it.Dirty || !it.ResealOnly {
			t.Fatalf("after the walk the file is dirty=%v, reseal alone %v; want it on its way sealed",
				it.Dirty, it.ResealOnly)
		}
	})
}
