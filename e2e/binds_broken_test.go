//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestABrokenListOfBindingsLeavesTheMountUp(t *testing.T) {
	e := startEmu(t)
	workDocs(e)
	d := newDaemon(t, e)
	asService(t, "the list of bindings is in the cache of the service, where a cut short write of it stays", func() {
		if err := os.WriteFile(filepath.Join(d.cache, "mounts.json"), []byte("{not json"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	d.start()
	requireA(t, d.path("Work/Docs/a.txt"))
	want := filepath.Join(d.cache, "mounts.json") + " cannot be read"
	if out, err := d.mountCmd("list"); err == nil || !strings.Contains(out, want) {
		t.Fatalf("mount list: %v\n%s", err, out)
	}
	out, err := rootCmd(t.Context(), daemonBin(t), "status", "--config",
		filepath.Join(d.dir, "config.toml")).CombinedOutput()
	if err != nil || !strings.Contains(string(out), want) {
		t.Fatalf("status: %v\n%s", err, out)
	}
}
