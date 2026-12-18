//go:build e2e

package e2e

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestADaemonWithoutWriteChangesNothing(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	e.WriteFile(docs, "a.txt", []byte("hello"))
	d := newDaemon(t, e)
	d.readOnly = true
	d.start()

	if got, err := os.ReadFile(d.path("Docs/a.txt")); err != nil || string(got) != "hello" {
		t.Fatalf("read of a file: %q, %v", got, err)
	}
	requireEveryChangeRefused(t, d)
	if out, ok := syncNow(t, d); ok || !strings.Contains(out, "read-only") {
		t.Errorf("sync of a read-only daemon ends well or says not why:\n%s", out)
	}
	out, err := exec.CommandContext(t.Context(), daemonBin(t), "status", "--config",
		filepath.Join(d.dir, "config.toml")).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "mode:         read-only (beta default;") {
		t.Errorf("status of a read-only daemon, %v:\n%s", err, out)
	}

	e.WriteFile(docs, "theirs.txt", []byte("theirs"))
	waitFor(t, "a file new in Drive on the mount", func() bool {
		_, err := os.Stat(d.path("Docs/theirs.txt"))
		return err == nil
	})
	d.stop()
	for _, r := range e.Requests() {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			t.Errorf("a read-only daemon asked Drive %s %s", r.Method, r.Path)
		}
	}
}

func requireEveryChangeRefused(t *testing.T, d *daemon) {
	t.Helper()
	for what, change := range map[string]func() error{
		"a new file": func() error { return os.WriteFile(d.path("Docs/b.txt"), []byte("b"), 0o644) },
		"a write": func() error {
			f, err := os.OpenFile(d.path("Docs/a.txt"), os.O_WRONLY, 0)
			if err == nil {
				f.Close()
			}
			return err
		},
		"mkdir":  func() error { return os.Mkdir(d.path("Docs/new"), 0o755) },
		"rename": func() error { return os.Rename(d.path("Docs/a.txt"), d.path("Docs/c.txt")) },
		"rm":     func() error { return os.Remove(d.path("Docs/a.txt")) },
		"chmod":  func() error { return os.Chmod(d.path("Docs/a.txt"), 0o600) },
		"touch":  func() error { return os.Chtimes(d.path("Docs/a.txt"), time.Now(), time.Now()) },
	} {
		if err := change(); !errors.Is(err, syscall.EROFS) {
			t.Errorf("%s on the mount: %v, want EROFS", what, err)
		}
	}
}

func TestChangesLeftByAWritingDaemonWaitForWrites(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	e.WriteFile(docs, "a.txt", []byte("old"))
	d := newDaemon(t, e)
	d.stopGrace = "1s"
	d.start()
	e.SetOffline(true)
	for _, err := range []error{
		os.WriteFile(d.path("Docs/a.txt"), []byte("changed here"), 0o644),
		os.WriteFile(d.path("Docs/new.txt"), []byte("new here"), 0o644),
		os.Mkdir(d.path("Docs/dir"), 0o755),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	d.stop()
	e.SetOffline(false)
	requireHeldWithoutWrites(t, e, d, docs)

	d.readOnly = false
	d.start()
	waitFor(t, "the changes left in Drive", func() bool {
		a, _ := e.ByPath("Docs", "a.txt")
		n, _ := e.ByPath("Docs", "new.txt")
		_, dir := e.ByPath("Docs", "dir")
		return string(a.Content) == "changed here" && string(n.Content) == "new here" && dir
	})
	requireChangesHere(t, d)
}

func requireHeldWithoutWrites(t *testing.T, e *emu, d *daemon, docs string) {
	t.Helper()
	e.ResetRequests()
	d.readOnly = true
	d.start()
	e.WriteFile(docs, "theirs.txt", []byte("theirs"))
	waitFor(t, "a file new in Drive on the mount", func() bool {
		_, err := os.Stat(d.path("Docs/theirs.txt"))
		return err == nil
	})
	requireChangesHere(t, d)
	out, err := exec.CommandContext(t.Context(), daemonBin(t), "status", "--config",
		filepath.Join(d.dir, "config.toml")).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "held until a start with --write") ||
		!strings.Contains(string(out), "lost & found: 0 ") {
		t.Errorf("status of the read-only daemon with changes left, %v:\n%s", err, out)
	}
	d.stop()
	for _, r := range e.Requests() {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			t.Errorf("a read-only daemon asked Drive %s %s", r.Method, r.Path)
		}
	}
	if f, _ := e.ByPath("Docs", "a.txt"); string(f.Content) != "old" {
		t.Fatalf("Drive holds %q of a.txt before the start with writes", f.Content)
	}
}

func requireChangesHere(t *testing.T, d *daemon) {
	t.Helper()
	for name, want := range map[string]string{"Docs/a.txt": "changed here", "Docs/new.txt": "new here"} {
		if got, err := os.ReadFile(d.path(name)); err != nil || string(got) != want {
			t.Errorf("the mount shows %s as %q, %v; want %q", name, got, err, want)
		}
	}
	if fi, err := os.Stat(d.path("Docs/dir")); err != nil || !fi.IsDir() {
		t.Errorf("the mount shows no folder dir: %v", err)
	}
}
