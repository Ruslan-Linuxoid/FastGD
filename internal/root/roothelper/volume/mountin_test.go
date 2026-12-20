package volume

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestALinkOnTheWayToMountInMakesNothingWhereItPoints(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(s.MountIn, "a")); err != nil {
		t.Fatal(err)
	}
	s.MountIn = filepath.Join(s.MountIn, "a", "fastgd")

	s.Owner++
	if _, err := s.mount("you", false); err == nil || !strings.Contains(err.Error(), elsewhere) {
		t.Errorf("the mount through a link to a folder of another user gave %v", err)
	}
	if _, err := os.Lstat(filepath.Join(elsewhere, "fastgd")); !os.IsNotExist(err) {
		t.Fatalf("a folder was made where the link points: %v", err)
	}
	if len(s.volumes) != 0 {
		t.Fatalf("mounted at %q", s.volumes)
	}
}

func TestALinkOfTheOwnerLeadsMountInToItsFolder(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	disk, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(disk, filepath.Join(s.MountIn, "a")); err != nil {
		t.Fatal(err)
	}
	s.MountIn = filepath.Join(s.MountIn, "a", "fastgd")
	s.mounts(t, "you")
	if fi, err := os.Lstat(filepath.Join(disk, "fastgd")); err != nil || !fi.IsDir() {
		t.Fatalf("mount_in in the folder the link leads to is %v, %v", fi, err)
	}
	if want := filepath.Join(disk, "fastgd", "you"); len(s.volumes) != 1 || s.volumes[0] != want {
		t.Fatalf("mounted at %q, want only %s", s.volumes, want)
	}
}

func TestAMountInLinkedToNothingIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	gone := filepath.Join(t.TempDir(), "disk", "fastgd")
	link := filepath.Join(s.MountIn, "fastgd")
	if err := os.Symlink(gone, link); err != nil {
		t.Fatal(err)
	}
	s.MountIn = link
	_, err := s.mount("you", false)
	if err == nil || !strings.Contains(err.Error(), link) || !strings.Contains(err.Error(), gone) ||
		!strings.Contains(err.Error(), "not there") {
		t.Fatalf("the mount through a link to nothing gave %v", err)
	}
	if _, err := os.Lstat(gone); !os.IsNotExist(err) {
		t.Fatalf("something was made where the link points: %v", err)
	}
}

func TestAFolderPutInPlaceOfMountInMadeIsNotGivenAway(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.MountIn = filepath.Join(s.MountIn, "fastgd")
	other := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(filepath.Join(other, "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.made = func(int, string) {
		s.made = nil
		if err := os.Remove(s.MountIn); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(other, s.MountIn); err != nil {
			t.Fatal(err)
		}
	}
	s.refuses(t, "you", "with another folder put at the name of mount_in")
	if fi, err := os.Stat(s.MountIn); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("the folder put in place of mount_in is %v, %v; want it as it was, 0700", fi, err)
	}
}

func TestAnEmptyFolderOfAnotherUserPutInPlaceOfMountInIsNotGivenAway(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.MountIn = filepath.Join(s.MountIn, "fastgd")
	s.made = func(int, string) {
		s.made = nil
		s.stranger = true
	}
	s.refuses(t, "you", "with a folder of another user put at the name of mount_in")
}
