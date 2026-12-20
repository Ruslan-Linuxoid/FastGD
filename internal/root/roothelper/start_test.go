package roothelper

import (
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/volume"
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

		if err := os.WriteFile(os.Getenv(pidFileEnv), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(os.Getenv(pidFileEnv))
		_ = RunHelper(slog.New(slog.NewTextHandler(os.Stderr, nil)), dir, os.Getuid(), os.Getgid(),
			[2]int{os.Getuid(), os.Getgid()}, filepath.Join(dir, "places.json"), [2]uint32{0o644, 0o755}, nil,
			os.NewFile(HelperFD, "daemon"), os.NewFile(CopyFD, "copies"), os.NewFile(WatchFD, "watches"),
			os.NewFile(volume.FD, "volume"))
		os.Exit(0)
	}
}

func TestTheHelperEndsWithADaemonWhoseStartFails(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "helper.pid")
	if err := unix.Mkfifo(pidFile, 0o600); err != nil {
		t.Fatal(err)
	}
	daemon := exec.Command(os.Args[0], "-test.run=^TestStandIn$")
	daemon.Env = append(os.Environ(), roleEnv+"="+roleDaemon, pidFileEnv+"="+pidFile)
	if err := daemon.Run(); err == nil {
		t.Fatal("the stand-in of the daemon did not fail its start")
	}

	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatalf("scenario not built: the helper wrote %q for its pid", data)
	}

	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	ended(t, pid)
}

func ended(t *testing.T, pid int) {
	t.Helper()
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fd) }()
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for {
		_, err := unix.Poll(fds, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		return
	}
}
