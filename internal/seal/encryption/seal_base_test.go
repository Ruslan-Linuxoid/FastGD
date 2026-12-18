//go:build testhooks

package encryption_test

import (
	"context"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestTheBaseOfASealedFileComesOpenedFromItsRevision(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	content := testenv.RandomBytes(256<<10, 380)
	fstest.SealedInDrive(t, env, content)
	env.Emu.Update(env.Emu.Root(), func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
	})
	env.Start()
	fstest.ChangedUnfetched(t, env)
	patch := testenv.RandomBytes(4096, 381)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 8192, patch)
	env.FS.Files.Release(fh)
	copy(content[8192:], patch)
	env.Emu.Update(fstest.Item(t, env, "f.bin").ID, func(f *driveemulator.File) {
		f.Content = testenv.RandomBytes(1000, 382)
	})
	env.FS.FillBases(context.Background())
	fstest.RequireWholeOffline(t, env, content)
}
