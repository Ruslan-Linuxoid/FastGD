//go:build testhooks

package conflicts_test

import (
	"context"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func TestAConflictIsNamedByTheClockOfTheDaemon(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, _ := fstest.Report(t, env)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(10000, 402) })
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	want := lostfound.Conflicted("a.odt", env.Clock.Now())
	if names := fstest.LostNames(env, fstest.LostDir+"/Reports/2026"); len(names) != 1 || names[0] != want {
		t.Fatalf("Lost and Found holds %q, want %q", names, want)
	}
}
