//go:build testhooks

package upload_test

import (
	"bytes"
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func keyOf(t *testing.T, env *testenv.Env) *encryption.Key {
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
	return key
}

func sealedBy(t *testing.T, env *testenv.Env, key *encryption.Key, id string, content []byte) []byte {
	t.Helper()
	var seal bytes.Buffer
	if _, err := key.Seal(&seal, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	env.Emu.Update(id, func(f *driveemulator.File) {
		f.Content = seal.Bytes()
		f.AppProperties = map[string]string{"fastgdSeal": "age", "fastgdSize": strconv.Itoa(len(content))}
	})
	return seal.Bytes()
}

func overtake(t *testing.T, env *testenv.Env, change func()) {
	t.Helper()
	release := env.Emu.HoldUploads()
	env.Clock.Advance(20 * time.Minute)
	done := make(chan struct{})
	go func() {
		env.FS.SyncOnce(context.Background())
		close(done)
	}()
	testenv.WaitUntil(t, func() bool { return env.Emu.UploadsWaiting() > 0 })
	change()
	fstest.Poll(t, env)
	release()
	<-done
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	fstest.Poll(t, env)
}

func TestASealedVersionOvertakingASealedUploadStays(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		key := keyOf(t, env)
		vault := env.Emu.Mkdir(env.Emu.Root(), "Vault")
		env.Emu.Update(vault, func(f *driveemulator.File) {
			f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
		})
		id := env.Emu.WriteFile(vault, "a.txt", []byte("placeholder"))
		sealedBy(t, env, key, id, []byte("the first version"))
		env.Start()
		fstest.Poll(t, env)
		patch := []byte("written here")
		local := append(append([]byte(nil), patch...), []byte("the first version")[len(patch):]...)
		fh := fstest.OpenWriter(t, env, "Vault/a.txt", 0)
		fstest.Write(t, env, fh, 0, patch)
		env.FS.Files.Release(fh)
		theirs := []byte("written on another machine")
		var seal []byte
		overtake(t, env, func() { seal = sealedBy(t, env, key, id, theirs) })
		f, _ := env.Emu.Get(id)
		if !bytes.Equal(f.Content, seal) || f.AppProperties["fastgdSize"] != strconv.Itoa(len(theirs)) {
			t.Fatalf("Drive holds %d bytes of size %q under the name, want the seal from elsewhere", len(f.Content),
				f.AppProperties["fastgdSize"])
		}
		fstest.RequireShelved(t, env, "Vault", "a", ".txt", local)

		if left, _ := filepath.Glob(filepath.Join(env.Dir, "sealed", id+"-*")); len(left) > 0 {
			t.Fatalf("the seals of the file stay after its upload was overtaken: %v", left)
		}
	})
}

func TestAVersionFromTheWebOvertakingASealingAnewStays(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		fstest.SealedDrive(t, env)
		id := env.Emu.WriteFile(env.Emu.Root(), "w.txt", []byte("from the web"))
		fstest.Poll(t, env)
		theirs := []byte("from the web again")
		overtake(t, env, func() { env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs }) })
		if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, theirs) {
			t.Fatalf("Drive holds %q under the name, want the version from the web", f.Content)
		}
		if fstest.HasLost(env) {
			t.Fatal("Lost and Found keeps a copy of a sealing anew")
		}
	})
}

func TestASealedVersionOvertakingAnUnsealStays(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		key := keyOf(t, env)
		vault := env.Emu.Mkdir(env.Emu.Root(), "Vault")
		env.Emu.Update(vault, func(f *driveemulator.File) {
			f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
		})
		id := env.Emu.WriteFile(vault, "a.txt", []byte("placeholder"))
		sealedBy(t, env, key, id, []byte("sealed here before"))
		env.Start()
		fstest.Poll(t, env)
		fstest.ReadAll(t, env, "Vault/a.txt")
		if err := env.FS.SwitchSeal(vault, false); err != nil {
			t.Fatal(err)
		}
		theirs := []byte("sealed on another machine")
		var seal []byte
		overtake(t, env, func() { seal = sealedBy(t, env, key, id, theirs) })
		f, _ := env.Emu.Get(id)
		if !bytes.Equal(f.Content, seal) || f.AppProperties["fastgdSize"] != strconv.Itoa(len(theirs)) {
			t.Fatalf("Drive holds %d bytes of size %q under the name, want the seal from elsewhere", len(f.Content),
				f.AppProperties["fastgdSize"])
		}
	})
}
