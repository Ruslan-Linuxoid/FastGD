//go:build e2e

package e2e

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const stateAfter = 30 * time.Second

func keepingState(t *testing.T, d *daemon, place string, cond func() bool) func() bool {
	t.Helper()
	at := fast.Now().Add(onFast(stateAfter))
	return func() bool {
		if !at.IsZero() && fast.Now().After(at) {
			keepSwitchState(t, d, place)
			at = time.Time{}
		}
		return cond()
	}
}

func keepSwitchState(t *testing.T, d *daemon, place string) {
	t.Helper()
	asRoot(t, "the record of a failed test shows the cache of the service and root's lists", func() {
		writeSwitchState(t, d, place)
	})
}

func writeSwitchState(t *testing.T, d *daemon, place string) {
	t.Helper()
	w, done := daemonLog(t, io.Discard)
	defer done()
	fmt.Fprintf(w, "== the tree of %s\n", place)
	_ = filepath.WalkDir(place, func(p string, _ fs.DirEntry, err error) error {
		info, ierr := os.Lstat(p)
		if err != nil || ierr != nil {
			fmt.Fprintf(w, "%s: %v %v\n", p, err, ierr)
			return nil
		}
		uid := -1
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			uid = int(st.Uid)
		}
		fmt.Fprintf(w, "%s %v %d uid %d\n", p, info.Mode(), info.Size(), uid)
		return nil
	})
	for _, f := range []string{filepath.Join(d.cache, "mounts.json"), filepath.Join(d.dir, "helper", "places.json"),
		filepath.Join(d.dir, "helper", "switches.json")} {
		data, err := os.ReadFile(f)
		fmt.Fprintf(w, "== %s %v\n%s\n", f, err, data)
	}
}
