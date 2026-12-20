//go:build e2e

package e2e

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestAFolderOfAMountInAHomeIsBound(t *testing.T) {
	e := startEmu(t)
	workDocs(e)
	plans := e.Mkdir(e.Root(), "Plans")
	e.WriteGoogleFile(plans, "Plan", "application/vnd.google-apps.document")
	d := newDaemon(t, e)
	setFuseConf(t, "")
	d.start()
	at := places(t, d)
	if out := d.mustMount("add", "My Drive/Work/Docs", at+"/docs"); strings.TrimSpace(out) != "bound" {
		t.Fatalf("mount add said %q", out)
	}
	requireA(t, at+"/docs/a.txt")

	place := copyPlace(t, d, nil)
	startCopy(t, d, "My Drive/Plans", place)
	waitThere(t, filepath.Join(place, "Plan.gdoc"))

	if err := os.Chmod(filepath.Join(place, "Plan.gdoc"), 0o640); err != nil {
		t.Fatal(err)
	}
	d.mustMount("mode", place, "stream")
	waitFor(t, "the stream of Plans at the place", func() bool { return bound(place) })
	requireTakenOff(t, place, "Plan.gdoc")
	d.stop()
}

func requireTakenOff(t *testing.T, place, name string) {
	t.Helper()
	under := filepath.Join(t.TempDir(), "under")
	if err := os.Mkdir(under, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mount(filepath.Dir(place), under, "", syscall.MS_BIND, ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(under, syscall.MNT_DETACH) })
	if _, err := os.Lstat(filepath.Join(under, filepath.Base(place), name)); !os.IsNotExist(err) {
		t.Fatalf("%s stays at the place under its binding: %v", name, err)
	}
}

func TestAPlaceInAHomeIsBoundOnce(t *testing.T) {
	e := startEmu(t)
	workDocs(e)
	d := newDaemon(t, e)
	setFuseConf(t, "")
	d.start()
	places(t, d)
	place := filepath.Join(filepath.Dir(filepath.Dir(d.mnt)), "Docs")
	if out := d.mustMount("add", "My Drive/Work/Docs", place); strings.TrimSpace(out) != "bound" {
		t.Fatalf("mount add said %q", out)
	}
	requireA(t, place+"/a.txt")
	first := mountsAt(t, place)

	fast.Sleep(3 * time.Second)
	for _, again := range []string{"bound a folder of the mount", "unbind a binding", "bind a folder of the list"} {
		if strings.Contains(d.out.String(), again) {
			t.Fatalf("the watch went to bind the folder again: the log tells %q\n%s", again, d.out)
		}
	}
	if now := mountsAt(t, place); len(first) != 1 || strings.Join(now, " ") != strings.Join(first, " ") {
		t.Fatalf("the mounts at %s are %v, then %v; want one, the same", place, first, now)
	}
	d.stop()
}

func mountsAt(t *testing.T, dir string) []string {
	t.Helper()
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var ids []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if fields := strings.Fields(sc.Text()); len(fields) > 4 && fields[4] == dir {
			ids = append(ids, fields[0])
		}
	}
	return ids
}
