package e2e

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func besideOn(t *testing.T, d *daemon) *daemon {
	t.Helper()
	d2 := newDaemon(t, d.emu)
	d2.setConfig(d2.cache, d.cache)
	d2.cache = d.cache
	return d2
}

func (d *daemon) setConfig(from, to string) {
	d.t.Helper()
	cfg := filepath.Join(d.dir, "config.toml")
	b, err := os.ReadFile(cfg)
	if err != nil {
		d.t.Fatal(err)
	}
	if !strings.Contains(string(b), strconv.Quote(from)) {
		d.t.Fatalf("the config has no %q", from)
	}
	b = []byte(strings.Replace(string(b), strconv.Quote(from), strconv.Quote(to), 1))
	if err := os.WriteFile(cfg, b, 0o644); err != nil {
		d.t.Fatal(err)
	}
}

func TestASecondDaemonOnTheCacheOfARunningOneEnds(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)
	d.start()
	out, err := besideOn(t, d).command().CombinedOutput()
	want := "process " + strconv.Itoa(d.cmd.Process.Pid)
	if err == nil || !strings.Contains(string(out), want) {
		t.Fatalf("the second daemon: %v, want it to end naming %q:\n%s", err, want, out)
	}
	if !d.running() {
		t.Fatal("the first daemon ended")
	}
}

func TestTheLockOfAKilledDaemonHoldsNoStartBack(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)
	d.start()
	d.kill()
	asService(t, "the lock is in the cache of the service", func() {
		if _, err := os.Stat(filepath.Join(d.cache, "daemon.lock")); err != nil {
			t.Fatalf("the killed daemon left no file of its lock: %v", err)
		}
	})
	d2 := besideOn(t, d)
	d2.start()
	d2.stop()
}
