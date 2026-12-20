package mounttable

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestUnescape(t *testing.T) {
	for in, want := range map[string]string{
		`/plain`:         "/plain",
		`/with\040space`: "/with space",
		`/tab\011end`:    "/tab\tend",
		`/back\134slash`: `/back\slash`,
		`/short\04`:      `/short\04`,
	} {
		if got := unescape(in); got != want {
			t.Errorf("unescape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRootIsMounted(t *testing.T) {
	types, err := At("/")
	if err != nil || len(types) == 0 {
		t.Fatalf("At(/) = %q, %v", types, err)
	}
}

func TestTheTopMountIsTheOneStatTells(t *testing.T) {
	var st syscall.Stat_t
	if err := syscall.Stat("/", &st); err != nil {
		t.Fatal(err)
	}
	if m, err := Top("/"); err != nil || m.Dev != st.Dev || m.Root != "/" {
		t.Errorf("the mount of / is %+v, %v; want the device %d, all of it", m, err, st.Dev)
	}
	if m, err := Top(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Errorf("a folder of no mount has the mount %+v", m)
	}
}

func TestReachedFollowsTheLinksOfTheReachablePart(t *testing.T) {
	dir := t.TempDir()
	homes := filepath.Join(dir, "data", "home")
	if err := os.MkdirAll(filepath.Join(homes, "you"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(homes, filepath.Join(dir, "home")); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(homes)
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		dir + "/home/you":                resolved + "/you",
		dir + "/home/you/fastgd/user":    resolved + "/you/fastgd/user",
		dir + "/home/./you/../you/later": resolved + "/you/later",
		"/":                              "/",
	} {
		if got := Reached(in); got != want {
			t.Errorf("Reached(%q) = %q; want %q", in, got, want)
		}
	}
}
