package roothelper

import (
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	roleEnv    = "FASTGD_TEST_ROLE"
	pidFileEnv = "FASTGD_TEST_HELPER_PID"
	roleDaemon = "daemon"
	roleHelper = "helper"
)

func TestStandIn(t *testing.T) {
	switch os.Getenv(roleEnv) {
	case roleDaemon:
		t.Setenv(roleEnv, roleHelper)
		log := slog.New(slog.NewTextHandler(os.Stderr, nil))
		if _, err := StartHelperTo(log, os.Stderr, os.Args[0], "-test.run=^TestStandIn$"); err != nil {
			t.Fatal(err)
		}

		os.Exit(1)
	case roleHelper:

		file := os.Getenv(pidFileEnv)
		if err := os.WriteFile(file+".tmp", []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(file+".tmp", file); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(os.Getenv(pidFileEnv))
		_ = RunHelper(slog.New(slog.NewTextHandler(os.Stderr, nil)), dir, os.Getuid(), os.Getgid(),
			filepath.Join(dir, "places.json"), [2]uint32{0o644, 0o755}, nil,
			os.NewFile(HelperFD, "daemon"), os.NewFile(CopyFD, "copies"), os.NewFile(WatchFD, "watches"))
		os.Exit(0)
	}
}

func TestTheHelperEndsWithADaemonWhoseStartFails(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "helper.pid")
	daemon := exec.Command(os.Args[0], "-test.run=^TestStandIn$")
	daemon.Env = append(os.Environ(), roleEnv+"="+roleDaemon, pidFileEnv+"="+pidFile)
	if err := daemon.Run(); err == nil {
		t.Fatal("the stand-in of the daemon did not fail its start")
	}
	pid := 0
	for deadline := time.Now().Add(10 * time.Second); pid == 0; time.Sleep(20 * time.Millisecond) {
		if data, err := os.ReadFile(pidFile); err == nil {
			pid, _ = strconv.Atoi(string(data))
		}
		if pid == 0 && time.Now().After(deadline) {
			t.Fatal("scenario not built: the helper did not start")
		}
	}

	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	for deadline := time.Now().Add(10 * time.Second); running(pid); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the helper %d outlives the daemon that started it", pid)
		}
	}
}

func running(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}

	_, after, _ := strings.Cut(string(stat), ") ")
	return !strings.HasPrefix(after, "Z")
}
