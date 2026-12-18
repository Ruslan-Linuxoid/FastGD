//go:build testhooks

package upload_test

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func TestAChunkHoldsTheTransferTimeTheDaemonIsTold(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.TransferTime = 4 * time.Second
		env.SetSpeed(driveapi.Speed{Upload: 3 * fstest.Mib / 2})
		fstest.SmallSessions(env)
		env.Start()
		env.FS.SeedUploadSpeed(64 * fstest.Mib)
		fstest.WriteFile(t, env, "", "f.bin", testenv.RandomBytes(fstest.SessionFrom+16*fstest.Mib, 386))
		fstest.UploadAll(t, env)
		if sizes := fstest.UploadsSeen(t, env).Sizes; len(sizes) == 0 || sizes[0] <= fstest.Mib {
			t.Fatalf("chunks of %v bytes in a transfer time of 4 s at 1.5 MiB/s, want the first over 1 MiB", sizes)
		}
	})
}

func TestAFailedUploadWaitsTheLeastBackoffTheDaemonIsTold(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Tune = func(o *filesystem.Options) { o.Tune.LeastBackoff = 250 * time.Millisecond }
	env.Start()
	fstest.WriteFile(t, env, "", "f.txt", []byte("x"))
	env.Emu.Limits.FailRequests(1<<20, http.StatusInternalServerError, "responseTooLarge", 0)
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	it := fstest.Item(t, env, "f.txt")
	if wait := it.NextTry.Sub(env.Clock.Now()); it.Attempts == 0 || wait <= 0 || wait >= 5*time.Second {
		t.Fatalf("after %d failed tries the next is in %v, want under the 5 s the upload takes by itself", it.Attempts, wait)
	}
}

func TestTheChunkFaultOfTheDaemonRunsBeforeTheChunks(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	var mu sync.Mutex
	var steps []string
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(step string) error {
			if _, err := strconv.ParseInt(step, 10, 64); err != nil && step != upload.Sealing {
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			steps = append(steps, step)
			return nil
		}
	}
	fstest.SmallSessions(env)
	env.Start()
	fstest.WriteFile(t, env, "", "f.bin", testenv.RandomBytes(fstest.SessionFrom+4*fstest.Mib, 386))
	fstest.UploadAll(t, env)
	mu.Lock()
	defer mu.Unlock()
	if len(steps) == 0 {
		t.Fatal("the chunk fault never ran in a resumable session")
	}
}

func TestAStartRequeuesTheOperationAKillLeftSending(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.WriteFile(t, env, "", "f.bin", []byte("cut by a kill"))
	ino := stored.Ino(env.MustResolve("f.bin").Ino)
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	if err := fstest.ExecSQL(env.Dir+"/meta.db", `UPDATE ops SET state = 1`); err != nil {
		t.Fatal(err)
	}
	env.Start()
	ops, err := env.FS.Rows().Ops(ino)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].State == stored.OpSending {
		t.Fatalf("after the start the file has operations %+v, want one in the queue", ops)
	}
}

func TestAStartGivesAnOperationToAChangeLeftWithoutOne(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.WriteFile(t, env, "", "f.bin", []byte("left without an operation"))
	ino := stored.Ino(env.MustResolve("f.bin").Ino)
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	if err := fstest.ExecSQL(env.Dir+"/meta.db", `DELETE FROM op_deps; DELETE FROM ops`); err != nil {
		t.Fatal(err)
	}
	env.Start()
	if ops, err := env.FS.Rows().Ops(ino); err != nil || len(ops) != 1 {
		t.Fatalf("after the start the file has operations %+v (%v), want one", ops, err)
	}
	fstest.UploadAll(t, env)
	fstest.InDrive(t, env, "f.bin")
}

func TestRunTopsUpThePoolOfFileIDs(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Start()
		fstest.AddIDs(t, env, 1)
		tree := env.FS.Tree()
		fstest.WriteFile(t, env, "", "f.bin", []byte("x"))
		if _, err := env.FS.GiveID(env.MustResolve("f.bin").Ino); err != nil {
			t.Fatal(err)
		}
		if n, err := tree.PoolSize(); err != nil || n != 0 {
			t.Fatalf("the pool holds %d fileIds (%v) once its last is taken, want none", n, err)
		}
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			env.FS.Run(ctx)
			close(done)
		}()
		t.Cleanup(func() {
			stop()
			<-done
		})
		fstest.TickBothClocks(env, 2*time.Second)
		if n, err := tree.PoolSize(); err != nil || n == 0 {
			t.Fatalf("the pool holds %d fileIds (%v) after the last was taken, want it topped up", n, err)
		}
	})
}

func TestRunTopsUpThePoolOfFileIDsAfterAStart(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Start()
		tree := env.FS.Tree()
		if n, err := tree.PoolSize(); err != nil || n != 0 {
			t.Fatalf("the pool holds %d fileIds (%v) after a start, want none", n, err)
		}
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			env.FS.Run(ctx)
			close(done)
		}()
		t.Cleanup(func() {
			stop()
			<-done
		})
		fstest.TickBothClocks(env, 2*time.Second)
		if n, err := tree.PoolSize(); err != nil || n == 0 {
			t.Fatalf("the pool holds %d fileIds (%v) once Run is under way, want it topped up", n, err)
		}
	})
}
