//go:build testhooks

package fstest

import (
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func SealedDrive(t *testing.T, env *testenv.Env, beside ...*testenv.Env) {
	t.Helper()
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
	for _, e := range append([]*testenv.Env{env}, beside...) {
		e.Tune = func(o *filesystem.Options) { o.Seal.Key = key }
		e.Start()
		Poll(t, e)
	}
}
