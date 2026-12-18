//go:build testhooks

package fstest

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func QueuedWork(t *testing.T, q *actionqueue.Queue) (*testenv.Env, string, uint64) {
	t.Helper()
	env := testenv.New(t)
	env.Tune = func(o *filesystem.Options) { o.Queue = q }
	work := env.Emu.Mkdir(env.Emu.Root(), "Work")
	env.Emu.WriteFile(work, "a.txt", []byte("a"))
	env.Start()
	return env, work, env.MustResolve("Work/a.txt").Ino
}
