//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	fastgd "github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

const pjdfstestDir = "/opt/pjdfstest"

const pjdfstestAtOnce = 8

//go:embed pjdfstest_skip.txt
var pjdfstestSkip string

const pjdfstestShards = 3

func TestPjdfstestInTheMountFailsOnlyWhatItsListNames0(t *testing.T) { pjdfstestShard(t, 0) }

func TestPjdfstestInTheMountFailsOnlyWhatItsListNames1(t *testing.T) { pjdfstestShard(t, 1) }

func TestPjdfstestInTheMountFailsOnlyWhatItsListNames2(t *testing.T) { pjdfstestShard(t, 2) }

func pjdfstestShard(t *testing.T, k int) {
	t.Helper()
	skip := readPjdfstestSkip(t, pjdfstestSkip)
	tests := filepath.Join(pjdfstestWithValues(t), "tests")
	all, err := filepath.Glob(filepath.Join(tests, "*", "*.t"))
	if err != nil || len(all) == 0 {
		t.Fatalf("no tests of pjdfstest in %s: %v", tests, err)
	}
	var files []string
	for i, f := range all {
		if i%pjdfstestShards == k {
			files = append(files, f)
		}
	}
	var wrong []string
	if k == 0 {
		wrong = pjdfstestNamesNone(skip, tests, all)
	}

	e := startEmuOnDisk(t, driveemulator.WithClock(clock.Real{}))
	d := newDaemon(t, e)
	d.env = append(d.env, fastgd.ClockEnv+"=")
	d.start()
	defer watchEmuMemory(t, e)()
	failed, outs := runAllPjdfstest(t, d, tests, files)
	if wrong = append(wrong, pjdfstestAgainstList(failed, skip)...); len(wrong) > 0 {

		logLostNotes(t, d)
		keepDaemonState(t, d)
		t.Fatalf("pjdfstest against pjdfstest_skip.txt:\n%s\nthe lines of TAP of these checks:\n%s",
			strings.Join(wrong, "\n"), strings.Join(tapLinesOf(wrong, outs), "\n"))
	}
}

func pjdfstestWithValues(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "pjdfstest")
	if out, err := ownerCmd(t, "cp", "-a", pjdfstestDir, root).CombinedOutput(); err != nil {
		t.Fatalf("cp %s: %v\n%s", pjdfstestDir, err, out)
	}
	misc := filepath.Join(root, "tests", "misc.sh")
	b, err := os.ReadFile(misc)
	if err != nil {
		t.Fatal(err)
	}

	const was = "\t\t\techo \"ok ${ntest}\"\n\t\telse\n\t\t\techo \"ok ${ntest} # TODO ${todomsg}\"\n" +
		"\t\tfi\n\telse\n\t\tif [ -z \"${todomsg}\" ]; then\n\t\t\techo \"not ok ${ntest}\"\n"
	s := string(b)
	if strings.Count(s, was) != 1 {
		t.Fatalf("%s: test_check is not the one this copy knows", misc)
	}
	now := strings.Replace(was, "ok ${ntest}\"", "ok ${ntest} - test_check $*\"", 1)
	now = strings.Replace(now, "not ok ${ntest}\"", "not ok ${ntest} - test_check $*\"", 1)
	s = strings.Replace(s, was, now, 1)
	if err := os.WriteFile(misc, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	splitChown00(t, filepath.Join(root, "tests"))
	splitRenameSticky(t, filepath.Join(root, "tests"), "09.t")
	splitRenameSticky(t, filepath.Join(root, "tests"), "10.t")
	return root
}

func tapLinesOf(wrong []string, outs map[string][]byte) []string {
	var lines []string
	for _, w := range wrong {
		var name string
		var n int
		if _, err := fmt.Sscanf(w, "%s %d:", &name, &n); err != nil {
			continue
		}
		for line := range strings.Lines(string(outs[name])) {
			if k, _, ok := tapCheck(strings.TrimSpace(line)); ok && k == n {
				lines = append(lines, name+": "+strings.TrimSpace(line))
			}
		}
	}
	return lines
}

func runAllPjdfstest(t *testing.T, d *daemon, tests string, files []string) (map[string][]int, map[string][]byte) {
	t.Helper()
	failed := make(map[string][]int, len(files))
	outs := make(map[string][]byte, len(files))

	links := t.TempDir()
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, pjdfstestAtOnce)
	for i, f := range files {
		name := strings.TrimPrefix(f, tests+"/")
		dir := d.path(fmt.Sprintf("pjd%03d", i))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(links, filepath.Base(dir))
		if err := os.Symlink(dir, link); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			bad, out := runPjdfstest(t, f, link)
			mu.Lock()
			failed[name], outs[name] = bad, out
			mu.Unlock()
		})
	}
	wg.Wait()
	return failed, outs
}

func pjdfstestAgainstList(failed map[string][]int, skip map[string]pjdfstestSkipped) []string {
	wrong := make([]string, 0, len(failed))
	for _, name := range slices.Sorted(maps.Keys(failed)) {
		s := skip[name]
		wrong = append(wrong, s.against(name, failed[name])...)
	}
	return wrong
}

func pjdfstestNamesNone(skip map[string]pjdfstestSkipped, tests string, all []string) []string {
	var wrong []string
	for _, name := range slices.Sorted(maps.Keys(skip)) {
		if !slices.Contains(all, filepath.Join(tests, name)) {
			wrong = append(wrong, name+": the list names it, and pjdfstest has no such file")
		}
	}
	return wrong
}

func runPjdfstest(t *testing.T, f, dir string) ([]int, []byte) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stop := fast.AfterFunc(onFast(10*time.Minute), cancel)
	defer stop.Stop()
	cmd := rootTool(ctx, "pjdfstest checks the calls of POSIX as root, chown and the rights of other users among them",
		"bash", f)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	bad := failedChecks(out)
	if ctx.Err() != nil {
		t.Errorf("%s: %v\n%s", f, ctx.Err(), out)
	} else if err != nil && len(bad) == 0 {
		t.Errorf("%s: %v\n%s", f, err, out)
	}
	return bad, out
}

func failedChecks(out []byte) []int {
	var bad []int
	planned, seen := 0, map[int]bool{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if n, ok := strings.CutPrefix(line, "1.."); ok && planned == 0 {
			planned, _ = strconv.Atoi(n)
		}
		n, failed, ok := tapCheck(line)
		if !ok {
			continue
		}
		seen[n] = true
		if failed {
			bad = append(bad, n)
		}
	}
	bailed := strings.Contains(string(out), "\nBail out!")
	for n := 1; bailed && n <= planned; n++ {
		if !seen[n] {
			bad = append(bad, n)
		}
	}
	return bad
}

func tapCheck(line string) (n int, failed, ok bool) {
	rest, isFail := strings.CutPrefix(line, "not ok ")
	if !isFail {
		if rest, ok = strings.CutPrefix(line, "ok "); !ok {
			return 0, false, false
		}
	}
	num, _, _ := strings.Cut(rest, " ")
	n, err := strconv.Atoi(num)
	if err != nil {
		return 0, false, false
	}
	return n, isFail && !strings.Contains(rest, "# TODO"), true
}
