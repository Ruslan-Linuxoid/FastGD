//go:build e2e

package e2e

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

const (
	testUID = 4321
	testGID = 8765
)

func daemonBin(t *testing.T) string {
	t.Helper()
	b := os.Getenv("FASTGD_BIN")
	if b == "" {
		t.Fatal("FASTGD_BIN is not set: run the e2e tests with make e2e")
	}
	return b
}

type emu struct {
	*driveemulator.Emulator

	srv *httptest.Server
}

func startEmu(t *testing.T) *emu {
	t.Helper()
	e := driveemulator.New(driveemulator.WithClock(fast))
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	return &emu{Emulator: e, srv: srv}
}

type daemon struct {
	t     *testing.T
	emu   *emu
	dir   string
	mnt   string
	cache string
	cmd   *exec.Cmd
	out   *syncBuffer
	done  chan struct{}

	user string

	cacheLimit int64

	dieAfter string

	stopGrace string

	env     []string
	readyIn time.Duration

	logLag time.Duration

	helperLog string

	readOnly bool
	starting func(out *syncBuffer)
}

func newDaemon(t *testing.T, e *emu) *daemon {
	t.Helper()
	return newServiceDaemon(t, e, t.TempDir())
}

func newDaemonIn(t *testing.T, e *emu, dir, clientID, token string) *daemon {
	t.Helper()
	in := machineMountIn(t)
	d := &daemon{t: t, emu: e, dir: dir, mnt: config.MountFolder(in, driveemulator.Email),
		cache: serviceDir(t, filepath.Join(dir, "cache")), user: serviceUser}
	client := ""
	if clientID != "" {
		client = fmt.Sprintf("client_id_file = %q\n", clientID)
	}
	cfg := packageConfig(t, in, fmt.Sprintf(`cache_dir = %q
cache_size = "1G"
%stoken_file = %q
places = %q
places_moved = %q
`, d.cache, client, token, filepath.Join(dir, "helper", "places.json"),
		filepath.Join(rootDir(t, filepath.Join(dir, "moved")), "places.moved")))
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { rooted(t, func() { _ = os.RemoveAll(dir) }) })
	t.Cleanup(d.cleanup)
	return d
}

func (d *daemon) start() {
	d.t.Helper()
	sock := filepath.Join(d.dir, "notify.sock")
	_ = os.Remove(sock)
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sock, Net: "unixgram"})
	if err != nil {
		d.t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := os.Chmod(sock, 0o666); err != nil {
		d.t.Fatal(err)
	}
	ready := make(chan struct{})
	go waitForReady(conn, ready)

	d.out = &syncBuffer{}
	d.cmd = d.command()
	d.cmd.Env = append(d.cmd.Env, "NOTIFY_SOCKET="+sock)
	log, logged := daemonLog(d.t, lagged(d.out, d.logLag))
	d.cmd.Stdout = log
	d.cmd.Stderr = log
	if err := d.cmd.Start(); err != nil {
		logged()
		d.t.Fatal(err)
	}
	d.done = make(chan struct{})
	if d.helperLog != "" {
		go followHelper(d.helperLog, d.out, d.done)
	}
	go waitEnd(d.cmd, d.out, logged, d.done)
	go d.whileStarting()
	select {
	case <-ready:
		if !liveMount(d.mnt) {
			d.t.Fatalf("READY=1 came before the mount answered:\n%s", d.out)
		}
	case <-d.done:
		d.t.Fatalf("daemon exited before it was ready (%v):\n%s", d.cmd.ProcessState, d.out)
	case <-fast.After(onFast(cmp.Or(d.readyIn, 30*time.Second))):
		d.t.Fatalf("no READY=1 after %v:\n%s", cmp.Or(d.readyIn, 30*time.Second), d.out)
	}
}

func waitForReady(conn *net.UnixConn, ready chan<- struct{}) {
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return
		}
		if strings.Contains(string(buf[:n]), "READY=1") {
			close(ready)
			return
		}
	}
}

func (d *daemon) command() *exec.Cmd {
	d.skipWithoutHooks()
	cmd := rootCmd(context.Background(), daemonBin(d.t), "run", "--config", filepath.Join(d.dir,
		"config.toml"), "--write="+strconv.FormatBool(!d.readOnly))

	var timers []string
	if d.emu != nil {
		timers = shortTimers()
	}
	helper, path := helperLog(d.t)
	d.helperLog = path
	cmd.Env = append(append(append(append(os.Environ(), timers...), d.env...), coverEnv(d.t)...), helper...)
	if d.emu != nil {
		cmd.Env = append(cmd.Env, "FASTGD_DRIVE_URL="+d.emu.srv.URL)
	}
	if d.cacheLimit > 0 {
		cmd.Env = append(cmd.Env, fmt.Sprintf("FASTGD_CACHE_LIMIT=%d", d.cacheLimit))
	}
	if d.dieAfter != "" {
		cmd.Env = append(cmd.Env, "FASTGD_DIE_AFTER="+d.dieAfter)
	}
	if d.stopGrace != "" {
		cmd.Env = append(cmd.Env, "FASTGD_STOP_GRACE="+d.stopGrace)
	}
	if d.user != "" {
		cmd.Args = append(cmd.Args, "--user", d.user)
	}
	return cmd
}

func openPath(t *testing.T, dir string) {
	t.Helper()
	for _, p := range []string{filepath.Dir(dir), dir} {
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func (d *daemon) stop() {
	d.t.Helper()
	if err := d.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		d.t.Fatal(err)
	}
	select {
	case <-d.done:
	case <-fast.After(onFast(20 * time.Second)):
		d.t.Fatalf("daemon did not exit after SIGTERM:\n%s", d.out)
	}
	if code := d.cmd.ProcessState.ExitCode(); code != 0 {
		d.t.Fatalf("daemon exited with %d:\n%s", code, d.out)
	}
}

func (d *daemon) running() bool {
	if d.done == nil {
		return false
	}
	select {
	case <-d.done:
		return false
	default:
		return true
	}
}

func (d *daemon) cleanup() {
	if d.running() {
		_ = d.cmd.Process.Kill()
		<-d.done
	}
	if mounted(d.mnt) {
		_ = syscall.Unmount(d.mnt, syscall.MNT_DETACH)
	}
	if (d.t.Failed() || os.Getenv("E2E_DAEMON_LOG") != "") && d.out != nil {
		d.t.Logf("daemon log:\n%s", d.out)
	}
}

func mounted(dir string) bool {
	types, err := mounttable.At(dir)
	return err == nil && len(types) > 0
}

func liveMount(dir string) bool {
	if !mounted(dir) {
		return false
	}
	_, err := os.ReadDir(dir)
	return err == nil
}
