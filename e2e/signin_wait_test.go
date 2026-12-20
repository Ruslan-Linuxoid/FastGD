//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

func TestAServiceWithoutASignInWaitsForFastgd(t *testing.T) {
	waitsForFastgd(t, false, "no sign-in yet: run fastgd")
}

func TestAServiceWithoutTheOwnerWaitsForFastgd(t *testing.T) {
	waitsForFastgd(t, true, "no owner of the mount yet: run fastgd")
}

func waitsForFastgd(t *testing.T, signedIn bool, waiting string) {
	t.Helper()
	e := startEmu(t)
	e.WriteFile(e.Root(), "a.txt", []byte("the content of a"))
	d, cfgPath := daemonWithoutOwner(t, e, signedIn)
	given := givenSignIn(t)
	type seen struct {
		status, told string
		mounted      bool
		err          error
	}
	got := make(chan seen, 1)
	d.starting = func(out *syncBuffer) {
		out.waitFor(waiting)
		var s seen
		st, _ := rootCmd(t.Context(), daemonBin(t), "status", "--config", cfgPath).CombinedOutput()
		s.status, s.mounted = string(st), liveMount(d.mnt)
		cmd := rootCmd(t.Context(), daemonBin(t), "--token", given, "-config", cfgPath)
		cmd.Env = append(os.Environ(), fmt.Sprintf("SUDO_UID=%d", testUID), fmt.Sprintf("SUDO_GID=%d", testGID),
			"SUDO_USER="+ownerName)
		told, err := cmd.CombinedOutput()
		s.told, s.err = string(told), err
		got <- s
	}
	d.start()
	s := <-got
	if !strings.Contains(s.status, "none yet: run fastgd") || s.mounted {
		t.Fatalf("while it waits, the mount is up %v and status tells:\n%s", s.mounted, s.status)
	}
	if s.err != nil || !strings.Contains(s.told, "Drive is at "+d.mnt) {
		t.Fatalf("fastgd -token: %v\n%s", s.err, s.told)
	}
	requireContent(t, d.path("a.txt"), "the content of a")
	requireHelperFor(t, d, testUID, testGID)
	cfg, err := os.ReadFile(cfgPath)
	if err != nil || !strings.Contains(string(cfg), fmt.Sprintf("uid = %d\ngid = %d\n", testUID, testGID)) {
		t.Fatalf("the config has no owner who ran fastgd: %v\n%s", err, cfg)
	}
	d.logsOnce(waiting)
}

func requireHelperFor(t *testing.T, d *daemon, uid, gid int) {
	t.Helper()
	want := fmt.Sprintf(" --uid %d --gid %d ", uid, gid)
	var lines []string
	for _, kid := range childrenOf(t, d.cmd.Process.Pid) {
		line := cmdline(t, kid)
		if strings.Contains(line, "bind-helper") && strings.Contains(line, want) {
			return
		}
		lines = append(lines, line)
	}
	t.Fatalf("no helper writes for %d:%d; the daemon runs %q", uid, gid, lines)
}

func daemonWithoutOwner(t *testing.T, e *emu, signedIn bool) (*daemon, string) {
	t.Helper()
	g := refusingGoogle(t)
	dir, client, token := signInFiles(t, g.URL)
	d := newDaemonIn(t, e, dir, client, token)
	d.readyIn = 2 * time.Minute
	cfgPath := filepath.Join(dir, "config.toml")
	noOwner(t, cfgPath)

	d.mnt = config.MountFolder(ownerMountIn, driveemulator.Email)
	if signedIn {
		asService(t, "the sign-in is in the state of the service", func() {
			if err := signIn(token, "new"); err != nil {
				t.Fatal(err)
			}
		})
	}
	return d, cfgPath
}

func givenSignIn(t *testing.T) string {
	t.Helper()
	given := filepath.Join(t.TempDir(), "token.json")
	if err := signIn(given, "new"); err != nil {
		t.Fatal(err)
	}
	if err := signin.SaveEmail(given, driveemulator.Email); err != nil {
		t.Fatal(err)
	}
	return given
}

func noOwner(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(line, "uid = ") && !strings.HasPrefix(line, "gid = ") &&
			!strings.HasPrefix(line, "mount_in = ") {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(kept, "")), 0o644); err != nil {
		t.Fatal(err)
	}
}

const ownerName = "you"
