//go:build testhooks

package encryption_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func sealQueued(t *testing.T, env *testenv.Env, q *actionqueue.Queue) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seal.key")
	if err := encryption.Generate(path); err != nil {
		t.Fatal(err)
	}
	key, err := encryption.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	env.Tune = func(o *filesystem.Options) { o.Seal.Key, o.Queue = key, q }
	for _, name := range []string{"A", "B"} {
		env.Emu.WriteFile(env.Emu.Mkdir(env.Emu.Root(), name), strings.ToLower(name)+".txt", []byte("open "+name))
	}
	env.Start()
	fstest.Poll(t, env)
}

func TestAFileMadeDuringASealMarkWaitsForIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		q := actionqueue.New()
		sealQueued(t, env, q)
		a := fstest.Item(t, env, "A")

		chain, err := filetree.Chain(env.FS.Store(), a.ID)
		if err != nil {
			t.Fatal(err)
		}
		mark, err := q.Acquire(context.Background(), true, actionqueue.SealMark, actionqueue.Subtree(chain...))
		if err != nil {
			t.Fatal(err)
		}
		made := make(chan struct{})
		go func() {
			fstest.WriteFile(t, env, "A", "new.txt", []byte("made during the mark"))
			close(made)
		}()
		synctest.Wait()
		select {
		case <-made:
			t.Fatal("a file was made below the folder while its mark to seal went")
		default:
		}
		mark.Done()
		<-made
	})
}
