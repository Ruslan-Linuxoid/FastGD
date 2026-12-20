//go:build testhooks

package quota_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

const gib = int64(1) << 30

func cacheOn(t *testing.T, size, free int64) *testenv.Env {
	t.Helper()
	env := testenv.New(t)
	env.CacheSize = size
	env.Tune = func(o *filesystem.Options) {
		o.Room.Disk = fstest.DiskFunc(func() (int64, error) { return free, nil })
	}
	env.Start()
	env.Emu.Items.SetFilesUsage(8*gib, 0)
	if err := env.FS.RefreshQuota(context.Background()); err != nil {
		t.Fatal(err)
	}
	return env
}

func TestASmallDriveLeavesTheLimitToTheDisk(t *testing.T) {
	t.Parallel()
	env := cacheOn(t, 100*gib, 100*gib)
	if got, want := env.FS.CacheLimit(), 20*gib; got < want || got > want+gib/10 {
		t.Fatalf("with 8 GiB of files in Drive and 100 GiB free the limit is %d, want a fifth of the disk", got)
	}
	logged := env.Logs("the cache limit changed")
	if len(logged) == 0 || !strings.Contains(logged[len(logged)-1], "by=disk") {
		t.Fatalf("the log does not tell that the disk set the limit: %q", logged)
	}
	if st := fstest.ReadStatus(t, env); st.CacheLimitBy != "disk" {
		t.Fatalf("status reads the limit %d by %q, want by disk", st.CacheLimit, st.CacheLimitBy)
	}
}

func TestACacheSizeUnderTheDiskIsTheLimit(t *testing.T) {
	t.Parallel()
	env := cacheOn(t, 10*gib, 10_000*gib)
	if got := env.FS.CacheLimit(); got != 10*gib {
		t.Fatalf("with cache_size 10 GiB the limit is %d", got)
	}
	if st := fstest.ReadStatus(t, env); st.CacheLimit != 10*gib || st.CacheLimitBy != "cache_size" {
		t.Fatalf("status reads the limit %d by %q, want 10 GiB by cache_size", st.CacheLimit, st.CacheLimitBy)
	}
}
