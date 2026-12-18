//go:build e2e

package e2e

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const sleeperEnv = "FASTGD_QUIT_SLEEPER"

const relayEnv = "FASTGD_QUIT_RELAY"

func TestTheQuitOfTheCanaryReachesDaemonsAndTests(t *testing.T) {
	if p := os.Getenv(relayEnv); p != "" {
		relay(t, p)
		return
	}
	if os.Getenv(sleeperEnv) != "" {
		time.Sleep(time.Minute)
		return
	}
	dir := copiesOfSelf(t, "x.test", "fastgd", "fastgd-cover", "other", "relay.test", "sub/fastgd")
	relayed := filepath.Join(dir, "relay.log")

	sleeper := " -test.run '^" + t.Name() + "$' & "
	sh := "cd " + dir + "\nexport " + sleeperEnv + "=1\n" +
		"./x.test" + sleeper + "a=$!; ./fastgd" + sleeper + "b=$!; ./fastgd-cover" + sleeper + "c=$!; ./other" +
		sleeper + "d=$!; " + relayEnv + "=" + relayed + " ./relay.test" + sleeper + "e=$!\n" +
		"sleep 1\n" + quitOfRunTests(t) + "\n" +
		"sleep 1; kill -0 $d && echo other alive; kill -KILL $a $b $c $d $e 2>/dev/null\n" +
		"wait $a; echo test $?; wait $b; echo fastgd $?; wait $c; echo fastgd-cover $?\n"
	out, err := exec.CommandContext(t.Context(), "unshare", "--pid", "--fork", "--mount-proc", "sh", "-c", sh).
		CombinedOutput()
	if err != nil {
		t.Fatalf("quit in a namespace of its own: %v\n%s", err, out)
	}
	for _, want := range []string{"other alive", "test 2", "fastgd 2", "fastgd-cover 2"} {
		if !strings.Contains(string(out), want+"\n") {
			t.Fatalf("no %q:\n%s", want, out)
		}
	}
	if n := strings.Count(string(out), "SIGQUIT: quit"); n != 4 {
		t.Fatalf("%d processes printed their stacks on SIGQUIT; want 4:\n%s", n, out)
	}
	if b, err := os.ReadFile(relayed); err != nil || !strings.Contains(string(b), "SIGQUIT: quit") ||
		!strings.Contains(string(b), "time.Sleep(") {
		t.Fatalf("the stacks of the daemon are not whole in the log of its test binary: %v\n%s", err, b)
	}
}

func relay(t *testing.T, path string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(filepath.Dir(self), "sub", "fastgd"),
		"-test.run", "^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), relayEnv+"=")
	cmd.Stdout = lateWriter{f}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}

type lateWriter struct{ w io.Writer }

func (l lateWriter) Write(p []byte) (int, error) {
	time.Sleep(300 * time.Millisecond)
	return l.w.Write(p)
}

func quitOfRunTests(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile("tools/dev/runs/canary.py")
	if errors.Is(err, fs.ErrNotExist) && os.Getenv("FASTGD_E2E_RELEASE") != "" {
		t.Skip("a release carries no tools/dev/runs/canary.py, whose quit the test runs")
	}
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^QUIT = r'(.*)'$`).FindSubmatch(script)
	if m == nil {
		t.Fatal("tools/dev/runs/canary.py has no QUIT")
	}
	return string(m[1])
}

func copiesOfSelf(t *testing.T, names ...string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestTheDaemonOfATestWritesItsLogToTheFolderOfTheRun(t *testing.T) {
	root := os.Getenv("FASTGD_E2E_COVER")
	if root == "" {
		t.Skip("the run asks for no coverage: the e2e of a release")
	}
	emu := startEmu(t)
	one, other := newDaemon(t, emu), newDaemon(t, emu)
	for _, d := range []*daemon{one, other} {
		d.start()
		d.stop()
	}
	all, err := filepath.Glob(filepath.Join(root, "_daemon", t.Name()+".*.log"))
	logs := slices.DeleteFunc(slices.Clone(all), func(p string) bool { return strings.HasSuffix(p, ".helper.log") })
	if err != nil || len(logs) != 2 || len(all) != 4 {
		t.Fatalf("the logs of the daemons in the folder of the run are %v, %v; want two and two of helpers", all, err)
	}
	requireLogsOf(t, logs, one, other)
}

func requireLogsOf(t *testing.T, logs []string, one, other *daemon) {
	t.Helper()
	wrote := map[*daemon]bool{}
	for _, l := range logs {
		b, err := os.ReadFile(l)
		if err != nil || len(b) == 0 {
			t.Fatalf("the log %s: %v", l, err)
		}
		for _, d := range []*daemon{one, other} {
			wrote[d] = wrote[d] || strings.Contains(d.out.String(), string(b))
		}
	}
	if !wrote[one] || !wrote[other] {
		t.Fatalf("the logs %v hold the output of daemons %v; want both", logs, wrote)
	}
}
