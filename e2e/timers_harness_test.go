//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

func TestADaemonOfTheRealDriveRunsOnItsOwnIntervals(t *testing.T) {
	d := &daemon{t: t, dir: t.TempDir()}
	for _, kv := range d.command().Env {
		for _, short := range shortTimers() {
			if name, _, _ := strings.Cut(short, "="); strings.HasPrefix(kv, name+"=") {
				t.Errorf("a daemon of the real Drive runs with %s", kv)
			}
		}
	}
}
