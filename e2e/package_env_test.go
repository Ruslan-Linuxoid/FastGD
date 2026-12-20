//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

const (
	ownerHome    = "/home/you"
	ownerMountIn = ownerHome + "/fastgd"
)

const serviceUser = "fastgd"

var daemonUID, daemonGID uint32

func lookUpService() error {
	u, err := user.Lookup(serviceUser)
	if err != nil {
		return err
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return err
	}
	gid, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return err
	}
	daemonUID, daemonGID = uint32(uid), uint32(gid)
	return nil
}

func packageConfig(t *testing.T, mountIn, keys string) string {
	t.Helper()
	text, err := os.ReadFile(os.Getenv("FASTGD_PACKAGE_CONFIG"))
	if err != nil {
		t.Fatalf("the config of the package, named by docker/e2e.env: %v", err)
	}
	cfg, err := config.WithOwner(string(text)+"\n"+keys, testUID, testGID, mountIn)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

var machines = struct {
	sync.Mutex

	made map[string]int
}{made: map[string]int{}}

func machineMountIn(t *testing.T) string {
	t.Helper()
	machines.Lock()
	defer machines.Unlock()
	top, _, _ := strings.Cut(t.Name(), "/")
	machines.made[top]++
	if n := machines.made[top]; n > 1 {
		return fmt.Sprintf("%s-%d", ownerMountIn, n)
	}
	return ownerMountIn
}

func serviceDir(t *testing.T, dir string) string {
	t.Helper()
	rooted(t, func() {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(dir, int(daemonUID), int(daemonGID)); err != nil {
			t.Fatal(err)
		}
	})
	return dir
}

func rootDir(t *testing.T, dir string) string {
	t.Helper()
	rooted(t, func() {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	})
	return dir
}

func newServiceDaemon(t *testing.T, e *emu, dir string) *daemon {
	t.Helper()
	openPath(t, dir)
	state := serviceDir(t, filepath.Join(dir, "state"))
	return newDaemonIn(t, e, dir, "/dev/null", filepath.Join(state, "token.json"))
}

func (d *daemon) openModes() {
	d.t.Helper()
	path := filepath.Join(d.dir, "config.toml")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		d.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("file_mode = \"0644\"\ndir_mode = \"0755\"\n"); err != nil {
		d.t.Fatal(err)
	}
}

func signInFiles(t *testing.T, url string) (dir, client, token string) {
	t.Helper()
	dir = t.TempDir()
	openPath(t, dir)
	client = filepath.Join(dir, "client_id.json")
	if err := os.WriteFile(client, []byte(`{"installed":{"client_id":"id","client_secret":"s","auth_uri":"`+
		url+`/auth","token_uri":"`+url+`/token"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, client, filepath.Join(serviceDir(t, filepath.Join(dir, "state")), "token.json")
}

func (d *daemon) mountOutsideHome() {
	d.t.Helper()
	dir := d.t.TempDir()
	openPath(d.t, dir)
	in := filepath.Join(dir, "fastgd")
	replaceInFile(d.t, filepath.Join(d.dir, "config.toml"), "mount_in = "+strconv.Quote(filepath.Dir(d.mnt)),
		"mount_in = "+strconv.Quote(in))
	d.mnt = filepath.Join(in, filepath.Base(d.mnt))
}

func ownerCmd(t *testing.T, name string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.SysProcAttr = asOwner()
	cmd.Env = append(os.Environ(), "HOME="+ownerHome)
	return cmd
}
