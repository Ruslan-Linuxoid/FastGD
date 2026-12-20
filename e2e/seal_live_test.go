//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runSealKey(t *testing.T, d *daemon) (string, error) {
	t.Helper()
	out, err := rootCmd(t.Context(), daemonBin(t), "seal-key", "--config",
		filepath.Join(d.dir, "config.toml")).CombinedOutput()
	return string(out), err
}

func TestAKeyMadeWhileTheDaemonRunsIsTakenAtOnce(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	d := newDaemon(t, e)
	d.start()
	out, err := runSealKey(t, d)
	if err != nil || !strings.Contains(out, "the running daemon took the key") {
		t.Fatalf("seal-key: %v\n%s", err, out)
	}
	at := places(t, d)
	if got := d.mustMount("add", "--seal", "My Drive/Vault", at+"/vault"); strings.TrimSpace(got) != "bound" {
		t.Fatalf("mount add --seal answered %q", got)
	}
	secret := []byte("sealed with the key the daemon took")
	if err := os.WriteFile(filepath.Join(at, "vault", "a.txt"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, filepath.Join(d.dir, "seal.key"), secret, "Vault", "a.txt")
}

func TestADaemonWithAKeyRefusesAKeyOverIt(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	var kept []byte
	asRoot(t, "the key of sealed files is root's alone, as the package keeps it beside its config", func() {
		var err error
		if kept, err = os.ReadFile(key); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(key); err != nil {
			t.Fatal(err)
		}
	})
	out, err := runSealKey(t, d)
	if _, statErr := os.Stat(key); err == nil || !strings.Contains(out, "has a key of sealed files already") ||
		statErr == nil {
		t.Fatalf("seal-key over the key: %v, the file: %v\n%s", err, statErr, out)
	}
	asRoot(t, "the key of sealed files is root's alone, as the package keeps it beside its config", func() {
		if err := os.WriteFile(key, kept, 0o600); err != nil {
			t.Fatal(err)
		}
	})
	at := places(t, d)
	if got := d.mustMount("add", "--seal", "My Drive/Vault", at+"/vault"); strings.TrimSpace(got) != "bound" {
		t.Fatalf("mount add --seal answered %q", got)
	}
	secret := []byte("sealed with the key of the start")
	if err := os.WriteFile(filepath.Join(at, "vault", "a.txt"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, secret, "Vault", "a.txt")
}
