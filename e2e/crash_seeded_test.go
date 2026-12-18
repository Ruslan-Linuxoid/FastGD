//go:build e2e

package e2e

import (
	"crypto/md5"
	"strings"
	"testing"
	"time"
)

const seededCacheBackWithin = 20 * time.Second

func TestKillsLoseNothing(t *testing.T) { killsLoseNothing(t, 0) }

func TestKillsLoseNothingAgain(t *testing.T) { killsLoseNothing(t, 1) }

func TestAKillAmidAnUploadLosesNothing(t *testing.T) {
	r := newSeededRun(t, 2)
	r.killAmidUpload(t)
	r.requireAllInDriveAndTidy(t)
}

func killsLoseNothing(t *testing.T, half uint64) {
	t.Helper()
	r := newSeededRun(t, half)
	for round := range seededRounds {
		r.round(t, round)
	}
	r.requireAllInDriveAndTidy(t)
}

func (r *seededRun) requireAllInDriveAndTidy(t *testing.T) {
	t.Helper()

	for _, name := range r.names {
		f := r.files[name]
		if f == nil {
			continue
		}
		parts := strings.Split(name, "/")
		waitFor(t, "the upload of "+name, func() bool {
			got, ok := r.e.ByPath(parts...)
			return ok && md5.Sum(got.Content) == md5.Sum(f.want)
		})
	}
	waitFor(t, "no dirty file left", func() bool {
		return strings.Contains(status(t, r.d), "dirty files:  0,")
	})
	if out := status(t, r.d); !strings.Contains(out, "lost & found: 0 in") {
		t.Fatalf("seed %d: files went to Lost and Found with nothing changed in Drive:\n%s", r.seed, out)
	}

	waitForWithin(t, "the cache within its limit", seededCacheBackWithin, func() bool {
		return r.d.contentDU() <= seededCacheLimit+int64(len(r.files))*4096
	})
	r.d.stop()
	r.d.requireCachedIsDrives(r.seed)
}
