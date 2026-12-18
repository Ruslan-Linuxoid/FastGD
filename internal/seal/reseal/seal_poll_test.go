//go:build testhooks

package reseal_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func markToSeal(env *testenv.Env, id string) {
	env.Emu.Update(id, func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
	})
}

func TestAfterTheNetworkComesBackNothingGoesBeforeAPoll(t *testing.T) {
	t.Parallel()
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
	docs := env.Emu.Mkdir(env.Emu.Root(), "Docs")
	env.Start()
	env.Emu.SetOffline(true)
	if err := env.FS.PollChanges(context.Background()); err == nil {
		t.Fatal("scenario not built: a poll went through off the network")
	}
	markToSeal(env, docs)
	fstest.WriteFile(t, env, "Docs", "b.txt", []byte("written off the network"))
	env.Emu.SetOffline(false)
	if n := env.FS.RoundWithoutPoll(context.Background()); n != 0 {
		t.Fatalf("%d operations went to Drive before a poll read the mark of their folder", n)
	}
	if _, err := env.FS.SyncNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := fstest.Opened(t, key, fstest.InDrive(t, env, "Docs", "b.txt").Content); !bytes.Equal(got,
		[]byte("written off the network")) {
		t.Fatalf("Drive holds the seal of %q", got)
	}
}
