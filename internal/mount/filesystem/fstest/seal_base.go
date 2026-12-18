//go:build testhooks

package fstest

import (
	"bytes"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func SealedInDrive(t *testing.T, env *testenv.Env, content []byte) *encryption.Key {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seal.key")
	if err := encryption.Generate(path); err != nil {
		t.Fatal(err)
	}
	key, err := encryption.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	env.Tune = func(o *filesystem.Options) { o.Seal.Key = key }
	var sealed bytes.Buffer
	if _, err := key.Seal(&sealed, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", sealed.Bytes())
	env.Emu.Update(id, func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSeal": "age", "fastgdSize": strconv.Itoa(len(content))}
	})
	return key
}
