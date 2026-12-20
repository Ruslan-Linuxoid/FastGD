//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestAHomeBehindALinkMountsAndBinds(t *testing.T) {
	e := startEmu(t)
	workDocs(e)
	d := newDaemon(t, e)
	homes := d.homesThroughALink()
	setFuseConf(t, "")
	d.start()

	in := filepath.Join(homes, filepath.Base(ownerHome), "Linked")
	if err := os.Mkdir(in, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(in) })
	place := filepath.Join(in, "Docs")
	places(t, d)
	if out := d.mustMount("add", "My Drive/Work/Docs", place); strings.TrimSpace(out) != "bound" {
		t.Fatalf("mount add said %q\n%s", out, d.out)
	}
	requireA(t, place+"/a.txt")
	if err := d.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-d.done
	d.start()
	requireA(t, place+"/a.txt")
	resolved, err := filepath.EvalSymlinks(d.mnt)
	if err != nil {
		t.Fatal(err)
	}
	if ids := mountsAt(t, resolved); len(ids) != 1 {
		t.Fatalf("the mounts at %s are %v; want one, the dead mount cleared", resolved, ids)
	}
	d.stop()

	at, err := filepath.EvalSymlinks(place)
	if err != nil {
		t.Fatal(err)
	}
	if ids := mountsAt(t, at); len(ids) != 0 {
		t.Fatalf("the mounts at %s after the stop are %v; want none", at, ids)
	}
}

func (d *daemon) homesThroughALink() string {
	d.t.Helper()
	dir := d.t.TempDir()
	openPath(d.t, dir)
	homes := filepath.Join(dir, "homes")
	if err := os.Symlink(filepath.Dir(ownerHome), homes); err != nil {
		d.t.Fatal(err)
	}
	was := filepath.Dir(d.mnt)
	in := filepath.Join(homes, strings.TrimPrefix(was, filepath.Dir(ownerHome)))
	replaceInFile(d.t, filepath.Join(d.dir, "config.toml"), "mount_in = "+strconv.Quote(was),
		"mount_in = "+strconv.Quote(in))
	d.mnt = filepath.Join(in, filepath.Base(d.mnt))
	return homes
}
