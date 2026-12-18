package roothelper

import (
	"golang.org/x/sys/unix"

	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type copyStand struct {
	th     *testHelper
	source string
	place  string
}

func newCopyStand(t *testing.T) copyStand {
	t.Helper()
	th := newTestHelper(t)
	source := filepath.Join(th.mountPoint, "Work", "Docs", "a.txt")
	if err := os.WriteFile(source, []byte("drive"), 0o644); err != nil {
		t.Fatal(err)
	}
	place := filepath.Join(th.outside, "copy")
	return copyStand{th: th, source: source, place: place}
}

func (s copyStand) put(t *testing.T, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(s.place, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (s copyStand) step(rel string, replace bool) (string, error) {
	p, _, err := s.stepSeen(rel, replace)
	return p, err
}

func (s copyStand) stepSeen(rel string, replace bool) (string, *LocalEntry, error) {
	sum := md5.Sum([]byte("drive"))
	return s.th.copyStep(copyRequest{Op: copyFile, Root: s.place, Rel: rel, Source: s.source,
		MD5: hex.EncodeToString(sum[:]), Mtime: time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC).UnixNano(),
		Replace: replace})
}

func TestACopyStaysBelowItsPlace(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	if err := os.MkdirAll(s.place, 0o755); err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(s.th.outside, "away")
	if err := os.Mkdir(away, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(away, filepath.Join(s.place, "link")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"link/a.txt", "../a.txt", "/etc/a.txt", "sub/../../a.txt"} {
		if _, err := s.step(rel, true); err == nil {
			t.Errorf("a copy to %s went through", rel)
		}
	}
	if names, _ := os.ReadDir(away); len(names) != 0 {
		t.Fatalf("the copy went where the link leads: %v", names)
	}
}

func TestACopyKeepsWhatIsAtItsPlace(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.put(t, map[string]string{"sub/a.txt": "local", "sub/a (1).txt": "local too", "same.txt": "drive"})
	if got, err := s.step("sub/a.txt", false); err != nil || got != "sub/a (2).txt" {
		t.Fatalf("the copy over a file of other content went to %q, %v", got, err)
	}
	if got, err := s.step("same.txt", false); err != nil || got != "same.txt" {
		t.Fatalf("the copy over a file of the same content went to %q, %v", got, err)
	}
	if got, err := s.step("sub/a.txt", true); err != nil || got != "sub/a.txt" {
		t.Fatalf("the copy that replaces went to %q, %v", got, err)
	}
	requireHolds(t, s.place, map[string]string{"sub/a.txt": "drive", "sub/a (1).txt": "local too",
		"sub/a (2).txt": "drive"})
	fi, err := os.Stat(filepath.Join(s.place, "sub/a.txt"))
	if err != nil || !fi.ModTime().Equal(time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Fatalf("the copy was changed at %v, %v", fi.ModTime(), err)
	}
}

func requireHolds(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, want := range files {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
}

func TestACopyIsOfTheMountAlone(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.source = filepath.Join(s.th.outside, "secret")
	if err := os.WriteFile(s.source, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.step("a.txt", true); err == nil {
		t.Fatal("a file outside the mount was copied")
	}
}

func TestACopyGoesToTheOwnerAlone(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.put(t, map[string]string{"keep.txt": "k"})
	s.th.owner = os.Getuid() + 1
	if _, err := s.step("a.txt", true); err == nil || !strings.Contains(err.Error(), "owner of the mount") {
		t.Fatalf("a copy into a folder of another user: %v, want a refusal for the owner", err)
	}
	if _, err := os.Stat(filepath.Join(s.place, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("the refused copy is there: %v", err)
	}
}

func TestAFolderMadeIsGivenByItsDescriptor(t *testing.T) {
	t.Parallel()
	for _, swapped := range []string{"copy", "sub"} {
		t.Run(swapped, func(t *testing.T) {
			t.Parallel()
			s := newCopyStand(t)
			rootFile := filepath.Join(s.th.outside, "shadow")
			if err := os.WriteFile(rootFile, []byte("root"), 0o600); err != nil {
				t.Fatal(err)
			}
			var before unix.Stat_t
			made := map[string]string{"copy": s.place, "sub": filepath.Join(s.place, "sub")}[swapped]
			s.th.fault = on(stepAfterMake, func(name string) {
				if name != swapped {
					return
				}
				if os.Remove(made) != nil || os.Link(rootFile, made) != nil || unix.Stat(rootFile, &before) != nil {
					t.Error("the folder made is not swapped for a hard link")
				}
			})
			if _, _, err := s.th.copyStep(copyRequest{Op: copyDir, Root: s.place, Rel: "sub", Source: s.source}); err == nil {
				t.Fatal("a copy step went through a hard link put in place of its folder")
			}
			var after unix.Stat_t
			if err := unix.Stat(rootFile, &after); err != nil || after.Ctim != before.Ctim {
				t.Fatalf("the file put in place of the folder was changed: %v", err)
			}
		})
	}
}

func TestTheTimeOfACopyGoesByItsDescriptor(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	if err := os.MkdirAll(s.place, 0o755); err != nil {
		t.Fatal(err)
	}
	rootFile := filepath.Join(s.th.outside, "shadow")
	if err := os.WriteFile(rootFile, []byte("root"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	if err := os.Chtimes(rootFile, old, old); err != nil {
		t.Fatal(err)
	}
	s.th.fault = on(stepAfterChmod, func(name string) {
		written := filepath.Join(s.place, name)
		if os.Remove(written) != nil || os.Link(rootFile, written) != nil {
			t.Error("the file of the copy is not swapped for a hard link")
		}
	})
	_, _ = s.step("a.txt", false)
	if fi, err := os.Stat(rootFile); err != nil || !fi.ModTime().Equal(old) {
		t.Fatalf("the file put under the name of the copy took its time: %v, %v", fi.ModTime(), err)
	}
}
