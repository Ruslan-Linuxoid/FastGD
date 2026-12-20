//go:build e2e

package e2e

import (
	_ "embed"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

//go:embed switch_kill_test.go
var killTests []byte

func TestEveryStepOfAChangeOfModeIsCut(t *testing.T) {
	t.Parallel()
	cuts := cutsOf(t, "switch_kill_test.go", killTests)
	byName := map[string]string{}
	for _, s := range modeswitch.SwitchSteps() {
		byName["Step"+strings.ToUpper(s[:1])+s[1:]] = s
	}
	directions := map[string][]string{}
	for pair, names := range cuts {
		steps := make([]string, 0, len(names))
		for _, n := range names {
			s, ok := byName[n]
			if !ok {
				t.Fatalf("%s cuts after modeswitch.%s, no step of SwitchSteps", pair, n)
			}
			steps = append(steps, s)
		}
		slices.Sort(steps)
		dir := directionOf(pair)
		if had, ok := directions[dir]; ok && !slices.Equal(had, steps) {
			t.Errorf("a change %s is cut after %v in one pair of modes and %v in another", dir, had, steps)
		}
		directions[dir] = steps
	}
	all := append(slices.Clone(directions["to stream"]), directions["from stream"]...)
	slices.Sort(all)
	want := slices.Sorted(slices.Values(modeswitch.SwitchSteps()))
	if !slices.Equal(all, want) {
		t.Errorf("the changes are cut after %v, want each of %v once", directions, want)
	}
	if got := directions["between copies"]; !slices.Equal(got, []string{modeswitch.StepSaving}) {
		t.Errorf("a change between copies is cut after %v, want the step of saving", got)
	}
}

func directionOf(pair string) string {
	switch {
	case strings.HasSuffix(pair, " to stream"):
		return "to stream"
	case strings.HasPrefix(pair, "stream to "):
		return "from stream"
	}
	return "between copies"
}

func cutsOf(t *testing.T, name string, src []byte) map[string][]string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	cuts := map[string][]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if fn, ok := call.Fun.(*ast.Ident); !ok || fn.Name != "cutAChangeOfMode" {
			return true
		}
		from, to, step := literal(call.Args[1]), literal(call.Args[2]), ""
		if sel, ok := call.Args[3].(*ast.SelectorExpr); ok {
			step = sel.Sel.Name
		}
		if from == "" || to == "" || step == "" {
			t.Fatalf("%s: a call of cutAChangeOfMode not of two literal modes and a step of modeswitch", name)
		}
		pair := from + " to " + to
		cuts[pair] = append(cuts[pair], step)
		return true
	})
	if len(cuts) == 0 {
		t.Fatalf("%s cuts no change of mode", name)
	}
	return cuts
}

func literal(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return s
}

func beginBehind(t *testing.T, d *daemon, place string, from folderlist.Mode) {
	t.Helper()
	places := filepath.Join(d.dir, "helper", "places.json")
	asRoot(t, "root approves and begins the change, as the mount command run as root does", func() {
		if _, err := rootfiles.ApprovePlace(places, rootfiles.Place{Target: place, Mode: folderlist.Stream}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := rootfiles.BeginSwitch(places,
			rootfiles.Switch{Target: place, From: from, To: folderlist.Stream}); err != nil {
			t.Fatal(err)
		}
	})
}

func waitChangeToStreamEnded(t *testing.T, d *daemon, place string) {
	t.Helper()
	waitFor(t, "the change of mode taken to its end", keepingState(t, d, place, func() bool {
		if len(begunSwitches(t, d)) != 0 || !bound(place) {
			return false
		}

		out, err := d.mountCmd("list")
		return err == nil && strings.Contains(out, "\tstream\tbound")
	}))
}

func TestAChangeToStreamTheDaemonNeverHeardOfEndsAtTheStart(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"mine.txt": "mine"})
	d.mustMount("add", "--mode", "download", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	d.stop()
	beginBehind(t, d, place, folderlist.Download)
	d.start()
	waitChangeToStreamEnded(t, d, place)
	requireChangeEnded(t, e, d, docs, place, "download", "stream")
}

func TestAMirrorEmptiedOnItsWayToTheStreamIsBoundAtTheStart(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "--mode", "mirror", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	writePlace(t, place, "m.txt", "made at the place")
	waitFor(t, "the file made at the place in Drive", func() bool { return holds(e, docs, "m.txt", "made at the place") })
	d.stop()
	entries, err := os.ReadDir(place)
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range entries {
		if err := os.RemoveAll(filepath.Join(place, en.Name())); err != nil {
			t.Fatal(err)
		}
	}
	editRow(t, d, place, func(r *folderlist.Row) { r.Step, r.ToStream = modeswitch.StepEmptying, true })
	beginBehind(t, d, place, folderlist.Mirror)
	d.start()
	waitChangeToStreamEnded(t, d, place)
	requireChangeEnded(t, e, d, docs, place, "mirror", "stream")
}
