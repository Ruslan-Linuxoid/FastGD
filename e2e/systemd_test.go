//go:build e2e

package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestReadyComesAfterTheMountAnswers(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Photos")
	e.WriteFile(e.Root(), "a.txt", []byte("a"))
	d := newDaemon(t, e)
	d.start()
	if got := dirNames(t, d.myDrive()); !slices.Equal(got, []string{"Photos", "a.txt"}) {
		t.Fatalf("root lists %q right after READY=1", got)
	}
}

func TestOtherUsersReadTheMount(t *testing.T) {
	e := startEmu(t)
	dir := e.Mkdir(e.Root(), "shared")
	e.WriteFile(dir, "note.txt", []byte("for everyone"))
	d := newDaemon(t, e)
	d.openModes()
	d.mountOutsideHome()
	d.start()
	requireReadsAs(t, d, nobodyUID, nobodyGID, "shared", "note.txt", "for everyone")
}

const (
	nobodyUID = 65534
	nobodyGID = 65534
)

func requireReadsAs(t *testing.T, d *daemon, uid, gid uint32, dir, name, content string) {
	t.Helper()
	as := func(prog string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), prog, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s as %d: %v\n%s", prog, strings.Join(args, " "), uid, err, out)
		}
		return out
	}
	if out := as("ls", d.path(dir)); strings.TrimSpace(string(out)) != name {
		t.Fatalf("ls as %d: %q", uid, out)
	}
	if out := as("cat", d.path(dir+"/"+name)); !bytes.Equal(out, []byte(content)) {
		t.Fatalf("cat as %d: %q", uid, out)
	}
}

func setFuseConf(t *testing.T, content string) {
	t.Helper()
	old, err := os.ReadFile("/etc/fuse.conf")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	rooted(t, func() {
		if err := os.WriteFile("/etc/fuse.conf", []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	t.Cleanup(func() { rooted(t, func() { _ = os.WriteFile("/etc/fuse.conf", old, 0o644) }) })
}

func TestUnprivilegedDaemon(t *testing.T) {
	e := startEmu(t)
	dir := e.Mkdir(e.Root(), "shared")
	e.WriteFile(dir, "note.txt", []byte("for everyone"))
	d := newDaemon(t, e)
	setFuseConf(t, "")

	d.start()
	requireUser(t, d.cmd.Process.Pid, int(daemonUID))

	kids := childrenOf(t, d.cmd.Process.Pid)
	if len(kids) != 1 || !strings.Contains(cmdline(t, kids[0]), "bind-helper") {
		t.Fatalf("with an empty list the daemon runs %v", kids)
	}
	requireUser(t, kids[0], 0)
	requireReadsAs(t, d, testUID, testGID, "shared", "note.txt", "for everyone")
	d.stop()
	requireCleanMountPoint(t, d)

	d.start()
	if err := d.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-d.done
	d.start()
	requireReadsAs(t, d, testUID, testGID, "shared", "note.txt", "for everyone")
	d.stop()
	requireCleanMountPoint(t, d)
}

func TestMountIsTheOwnersAloneUnlessTheConfigOpensIt(t *testing.T) {
	e := startEmu(t)
	dir := e.Mkdir(e.Root(), "private")
	e.WriteFile(dir, "note.txt", []byte("for the owner"))
	d := newDaemon(t, e)
	openPath(t, d.dir)
	d.start()
	note := d.path("private/note.txt")
	if file, folder := modesOf(t, note, d.path("private")); file != 0o600 || folder != 0o700 {
		t.Fatalf("without modes in the config a file shows %o and a folder %o, want 0600 and 0700", file, folder)
	}
	if err := os.Chmod(note, 0o644); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	if file, _ := modesOf(t, note, d.path("private")); file != 0o600 {
		t.Fatalf("after chmod the file shows %o, want 0600 still", file)
	}
	requireAnotherUserCanDoNothing(t, d, note)
	if got, err := os.ReadFile(note); err != nil || string(got) != "for the owner" {
		t.Fatalf("after the other user's tries the file reads %q, %v", got, err)
	}
}

func modesOf(t *testing.T, note, folderPath string) (file, folder os.FileMode) {
	t.Helper()
	fi, err := os.Stat(note)
	if err != nil {
		t.Fatal(err)
	}
	di, err := os.Stat(folderPath)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm(), di.Mode().Perm()
}

func requireAnotherUserCanDoNothing(t *testing.T, d *daemon, note string) {
	t.Helper()
	for _, args := range [][]string{
		{"cat", note},
		{"ls", d.path("private")},
		{"sh", "-c", `echo x > "$0"`, note},
		{"rm", note},
		{"touch", d.path("private/new.txt")},
	} {
		cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: nobodyUID, Gid: nobodyGID}}
		out, err := cmd.CombinedOutput()
		if err := refused(err); err != nil || !strings.Contains(string(out), "Permission denied") {
			t.Fatalf("%s as another user: %v: %s", strings.Join(args, " "), err, out)
		}
	}
}

func refused(err error) error {
	var exit *exec.ExitError
	switch {
	case err == nil:
		return errors.New("went through")
	case !errors.As(err, &exit):
		return fmt.Errorf("did not run: %w", err)
	}
	return nil
}

func TestOnlyACommandThatRanAndFailedIsRefused(t *testing.T) {
	if err := refused(rootCmd(t.Context(), "false").Run()); err != nil {
		t.Errorf("a command that failed: %v, want refused", err)
	}
	if refused(nil) == nil {
		t.Error("a command that went through is refused")
	}
	if refused(&exec.Error{Name: "cat", Err: exec.ErrNotFound}) == nil {
		t.Error("a command not on the machine is refused")
	}
}
