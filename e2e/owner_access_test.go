//go:build e2e

package e2e

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	trampoline()
	if os.Geteuid() != 0 {
		os.Exit(m.Run())
	}
	if err := lookUpService(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: the user of the service:", err)
		os.Exit(2)
	}
	giveBack, err := ownSignIn()
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: the sign-in of the test account for the owner:", err)
		os.Exit(2)
	}
	if err := fileUser(testUID, testGID); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: reach the files as the owner:", err)
		os.Exit(2)
	}
	code := m.Run()
	err = fileUser(0, 0)
	if err == nil {
		err = giveBack()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: the renewed token back into the sign-in:", err)
		code = 2
	}
	os.Exit(code)
}

var fileMu sync.Mutex

func fileUser(uid, gid int) error {
	calls := [][3]uintptr{{syscall.SYS_SETGROUPS, 0, 0}, {syscall.SYS_SETFSGID, uintptr(gid), 0},
		{syscall.SYS_SETFSUID, uintptr(uid), 0}}
	if uid == 0 {
		calls = [][3]uintptr{calls[2], calls[1]}
	}
	for _, c := range calls {
		if _, _, e := syscall.AllThreadsSyscall(c[0], c[1], c[2], 0); e != 0 {
			return fmt.Errorf("syscall %d: %w", c[0], e)
		}
	}
	return nil
}

func rooted(tb testing.TB, fn func()) {
	tb.Helper()
	reachedAs(tb, 0, 0, fn)
}

func reachedAs(tb testing.TB, uid, gid int, fn func()) {
	tb.Helper()
	fileMu.Lock()
	defer fileMu.Unlock()
	if err := fileUser(uid, gid); err != nil {
		tb.Fatal(err)
	}
	defer func() {
		if err := fileUser(testUID, testGID); err != nil {
			tb.Fatal(err)
		}
	}()
	fn()
}

func asRoot(tb testing.TB, why string, fn func()) {
	tb.Helper()
	if why == "" {
		tb.Fatal("asRoot takes the reason the test reaches the files as root")
	}
	rooted(tb, fn)
}

func asService(tb testing.TB, why string, fn func()) {
	tb.Helper()
	if why == "" {
		tb.Fatal("asService takes the reason the test reaches the files as the service")
	}
	reachedAs(tb, int(daemonUID), int(daemonGID), fn)
}

func asOwner() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: testUID, Gid: testGID}}
}

const execFlag = "-e2e.exec="

func rootCmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	self, err := os.Executable()
	cmd.Args = append([]string{name, execFlag + cmd.Path}, args...)
	cmd.Path = self
	cmd.Err = errors.Join(cmd.Err, err)
	return cmd
}

func rootTool(ctx context.Context, why, name string, args ...string) *exec.Cmd {
	cmd := rootCmd(ctx, name, args...)
	if why == "" {
		cmd.Err = errors.Join(cmd.Err, errors.New("rootTool takes the reason the tool reaches the volume as root"))
	}
	return cmd
}

func trampoline() {
	if len(os.Args) < 2 || !strings.HasPrefix(os.Args[1], execFlag) {
		return
	}
	path := strings.TrimPrefix(os.Args[1], execFlag)
	err := syscall.Exec(path, append([]string{os.Args[0]}, os.Args[2:]...), os.Environ())
	fmt.Fprintln(os.Stderr, "e2e: exec", path+":", err)
	os.Exit(127)
}

func TestTheTestReachesFilesAsTheOwner(t *testing.T) {
	dir := t.TempDir()
	made := filepath.Join(dir, "made.txt")
	if err := os.WriteFile(made, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var st syscall.Stat_t
	if err := syscall.Stat(made, &st); err != nil || st.Uid != testUID || st.Gid != testGID {
		t.Fatalf("a file the test makes is of %d:%d, %v; want %d:%d", st.Uid, st.Gid, err, testUID, testGID)
	}
	requireAFolderOfRootShutButToAsRoot(t, filepath.Join(dir, "root"))
	cmd := exec.CommandContext(t.Context(), "id", "-u")
	cmd.SysProcAttr = asOwner()
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != strconv.Itoa(testUID) {
		t.Fatalf("a tool of asOwner runs as %q, %v", out, err)
	}

	aux := rootCmd(t.Context(), "/bin/true")
	aux.Env = append(os.Environ(), "LD_SHOW_AUXV=1")
	if out, err := aux.Output(); err != nil || !regexp.MustCompile(`(?m)^AT_SECURE:\s+0$`).Match(out) {
		t.Fatalf("a tool of rootCmd runs in the secure mode of the kernel: %v\n%s", err, out)
	}
}

func requireAFolderOfRootShutButToAsRoot(t *testing.T, shut string) {
	t.Helper()
	rooted(t, func() {
		if err := os.Mkdir(shut, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(shut, 0, 0); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := os.ReadDir(shut); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("a folder of 0700 of root reads to the test: %v", err)
	}
	asRoot(t, "the test of asRoot itself", func() {
		if _, err := os.ReadDir(shut); err != nil {
			t.Fatalf("asRoot does not read a folder of root: %v", err)
		}
	})
}
