//go:build e2e

package e2e

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestTheStacksOfTheHelperGoToAFileOfTheirOwn(t *testing.T) {
	root := os.Getenv("FASTGD_E2E_COVER")
	if root == "" {
		t.Skip("the logs of the daemons go to files in a run with coverage alone")
	}
	d := newDaemon(t, startEmu(t))
	d.start()
	quitWithHelper(t, d)
	logs, err := filepath.Glob(filepath.Join(root, "_daemon", t.Name()+".*.log"))
	if err != nil || len(logs) != 2 {
		t.Fatalf("the logs of the test are %v (%v); want the daemon's and the helper's", logs, err)
	}
	for _, p := range logs {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		helper := strings.HasSuffix(p, ".helper.log")
		if n := strings.Count(string(b), "SIGQUIT: quit"); n != 1 ||
			strings.Contains(string(b), "roothelper.RunHelper(") != helper {
			t.Fatalf("%s holds %d stacks, those of the helper %v; want 1, %v:\n%s", p, n, !helper, helper, b)
		}
	}
}

func quitWithHelper(t *testing.T, d *daemon) {
	t.Helper()
	kids := childrenOf(t, d.cmd.Process.Pid)
	if len(kids) != 1 || !strings.Contains(cmdline(t, kids[0]), "bind-helper") {
		t.Fatalf("the daemon runs %v", kids)
	}
	for _, pid := range []int{d.cmd.Process.Pid, kids[0]} {
		if err := syscall.Kill(pid, syscall.SIGQUIT); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-d.done:
	case <-fast.After(onFast(30 * time.Second)):
		t.Fatal("the daemon lives on after SIGQUIT")
	}
	waitGone(t, kids[0])
}

func waitGone(t *testing.T, pid int) {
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
