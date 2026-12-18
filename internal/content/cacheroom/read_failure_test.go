package cacheroom

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

type blind struct{ roomy }

func (blind) Free() (int64, error) { return 0, errors.New("statfs failed") }

func TestAFreeSpaceNotReadAndALimitNotTakenAreLogged(t *testing.T) {
	t.Parallel()
	told := &toldLimits{fail: true}
	c := limitCache(t, told)
	var log bytes.Buffer
	c.opt.Log = slog.New(slog.NewTextHandler(&log, nil))
	c.takeLimit(1020000, 0, "cache_size")
	free := c.free.Load()
	c.opt.Disk = blind{}
	c.WatchFree()
	if c.free.Load() != free {
		t.Errorf("a free space not read set it to %d, want %d as read last", c.free.Load(), free)
	}
	for _, what := range []string{"keep the cache limit", "statfs failed"} {
		if !strings.Contains(log.String(), what) {
			t.Errorf("the log tells nothing of %q:\n%s", what, log.String())
		}
	}
}
