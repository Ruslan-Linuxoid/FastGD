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
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestAVersionFromDriveIsSealedAnewAfterTheSpread(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		fstest.SealedDrive(t, env)
		env.Emu.WriteFile(env.Emu.Root(), "w.txt", []byte("from the web"))
		fstest.Poll(t, env)
		it, now := fstest.Item(t, env, "w.txt"), env.Clock.Now()
		if !it.Dirty || !it.ResealOnly || !it.UploadAfter.After(now) || it.UploadAfter.After(now.Add(time.Minute)) {
			t.Fatalf("the version from Drive is dirty=%v, reseal alone %v, due %v at %v; want it due within a minute",
				it.Dirty, it.ResealOnly, it.UploadAfter, now)
		}
		env.FS.SyncOnce(context.Background())
		if !fstest.Item(t, env, "w.txt").Dirty {
			t.Fatal("the version went to Drive sealed before the spread passed")
		}
		env.Clock.Advance(it.UploadAfter.Sub(now))
		env.FS.SyncOnce(context.Background())
		requireSealedInDrive(t, env, "w.txt")
	})
}

func TestAWalkOfThisMachineSealsAnewAtOnce(t *testing.T) {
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
		env.Emu.WriteFile(env.Emu.Mkdir(env.Emu.Root(), "A"), "a.txt", []byte("open"))
		env.Start()
		fstest.Poll(t, env)
		a, f := fstest.Item(t, env, "A"), fstest.Item(t, env, "A/a.txt")
		later := env.Clock.Now().Add(time.Hour)
		if err := env.FS.Store().InTx("a time to go later", func(tx database.Tx) error {
			_, err := tx.Exec(`UPDATE items SET upload_after = ? WHERE ino = ?`, later.UnixNano(), f.Ino)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if err := env.FS.SwitchSeal(a.ID, true); err != nil {
			t.Fatal(err)
		}
		if it := fstest.Item(t, env, "A/a.txt"); !it.Dirty || !it.UploadAfter.IsZero() {
			t.Fatalf("after the walk the file is dirty=%v, due %v; want it due at once", it.Dirty, it.UploadAfter)
		}
		env.FS.SyncOnce(context.Background())
		requireSealedInDrive(t, env, "A/a.txt")
	})
}

func TestASyncSealsAnewAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		fstest.SealedDrive(t, env)
		env.Emu.WriteFile(env.Emu.Root(), "w.txt", []byte("from the web"))
		fstest.Poll(t, env)
		if left, err := env.FS.SyncNow(context.Background()); err != nil || left != 0 {
			t.Fatalf("the sync left %d, %v", left, err)
		}
		requireSealedInDrive(t, env, "w.txt")
	})
}

func TestTwoMachinesSealAVersionFromDriveOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		one := testenv.New(t)
		other := one.Beside()
		fstest.SealedDrive(t, one, other)
		one.Emu.WriteFile(one.Emu.Root(), "w.txt", []byte("from the web"))
		var due [2]time.Time
		for i, env := range []*testenv.Env{one, other} {
			fstest.Poll(t, env)
			due[i] = fstest.Item(t, env, "w.txt").UploadAfter
		}
		first, second := due[0], due[1]
		if second.Before(first) {
			first, second = second, first
		}
		release := one.Emu.HoldUploads()
		one.Clock.Advance(first.Sub(one.Clock.Now()))
		done := make(chan struct{}, 2)
		for _, env := range []*testenv.Env{one, other} {
			go func() {
				env.FS.SyncOnce(context.Background())
				done <- struct{}{}
			}()
		}
		synctest.Wait()
		if n := one.Emu.UploadsWaiting(); n != 1 {
			release()
			t.Fatalf("%d uploads go at the first time, want the one of its machine", n)
		}
		release()
		<-done
		<-done
		one.Clock.Advance(second.Sub(one.Clock.Now()))
		for _, env := range []*testenv.Env{one, other} {
			fstest.Poll(t, env)
			env.FS.SyncOnce(context.Background())
		}
		if n := len(one.Logs("msg=uploaded")) + len(other.Logs("msg=uploaded")); n != 1 {
			t.Fatalf("the two machines sent the file %d times, want once", n)
		}
		for name, env := range map[string]*testenv.Env{"one": one, "other": other} {
			if fstest.HasLost(env) {
				t.Fatalf("Lost and Found of %s keeps a copy", name)
			}
			requireSealedInDrive(t, env, "w.txt")
		}
	})
}

func requireSealedInDrive(t *testing.T, env *testenv.Env, path string) {
	t.Helper()
	if it := fstest.Item(t, env, path); it.Dirty || it.SealSize == 0 {
		t.Fatalf("%s is dirty=%v, sealed %d bytes; want it in Drive sealed", path, it.Dirty, it.SealSize)
	}
}
