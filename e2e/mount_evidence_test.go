//go:build e2e

package e2e

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func (d *daemon) mountState(args []string) string {
	var b strings.Builder
	for _, a := range args {
		p := a
		switch {
		case filepath.IsAbs(a):
		case strings.HasPrefix(a, "My Drive/") || a == "My Drive":
			p = filepath.Join(d.mnt, a)
		default:
			continue
		}
		for _, q := range []string{filepath.Dir(p), p} {
			b.WriteString(statLine(q))
		}
	}
	b.WriteString("mounts under " + d.dir + ":\n")
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return b.String() + "  " + err.Error() + "\n"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.Contains(sc.Text(), d.dir) {
			b.WriteString("  " + sc.Text() + "\n")
		}
	}
	return b.String()
}

func statLine(p string) string {
	fi, err := os.Lstat(p)
	if err != nil {
		return fmt.Sprintf("%s: %v\n", p, err)
	}
	ino := uint64(0)
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		ino = st.Ino
	}
	return fmt.Sprintf("%s: %v inode %d\n", p, fi.Mode(), ino)
}

func TestAFailedMountLeavesTheStateOfItsPaths(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)
	d.start()
	place := filepath.Join(places(t, d), "none")
	got := d.mountState([]string{"add", "My Drive/None", place})
	for _, want := range []string{
		d.path("None") + ": lstat " + d.path("None") + ": no such file or directory",
		d.myDrive() + ": d",
		filepath.Dir(place) + ": d",
		"mounts under " + d.dir + ":",
		d.mnt,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the state of a failed mount holds no %q:\n%s", want, got)
		}
	}
}
