package roothelper

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func approvedStand(t *testing.T) (copyStand, string) {
	t.Helper()
	s := newCopyStand(t)
	path := filepath.Join(t.TempDir(), "helper", "places.json")
	s.th.places = rootfiles.Places{Path: path, Owner: os.Getuid()}
	return s, path
}

func approve(t *testing.T, path, target string, mode folderlist.Mode) {
	t.Helper()
	if _, err := rootfiles.ApprovePlace(path, rootfiles.Place{Target: target, Mode: mode}); err != nil {
		t.Fatal(err)
	}
}

func TestTheHelperTakesOnlyThePlacesRootApproved(t *testing.T) {
	t.Parallel()
	s, path := approvedStand(t)
	home := filepath.Join(s.th.outside, "home-owner")
	s.place = home
	s.put(t, map[string]string{".bashrc": "mine", ".ssh/id_ed25519": "PRIVATE KEY OF THE OWNER"})

	approve(t, path, home, folderlist.Stream)
	autostart := filepath.Join(home, ".config", "autostart")
	if err := s.th.bind(filepath.Join(s.th.mountPoint, "Work/Docs"), autostart); !errors.Is(err,
		folderlist.ErrNotApproved) {
		t.Fatalf("bind over an unapproved place: %v", err)
	}
	if _, err := os.Stat(autostart); !os.IsNotExist(err) || len(s.th.mounted) != 0 {
		t.Fatalf("the unapproved place was made or bound: %v, %q", err, s.th.mounted)
	}
	if _, err := s.step(".bashrc", true); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("a copy over the .bashrc of the owner: %v", err)
	}
	requireFile(t, filepath.Join(home, ".bashrc"), "mine")
	s.place = filepath.Join(home, ".ssh")
	if _, err := s.backupStep(t, copyRequest{Op: backupPut, Rel: "id_ed25519", Dest: "stolen"}); !errors.Is(err,
		folderlist.ErrNotApproved) {
		t.Fatalf("a backup of the keys of the owner: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.th.mountPoint, "Work", "Docs", "stolen")); !os.IsNotExist(err) {
		t.Fatalf("the key of the owner reached the mount: %v", err)
	}
	if _, _, err := s.th.checkPlace(home, s.source); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("the check of an unapproved place of a copy: %v", err)
	}
}

func TestAnApprovedPlaceIsTakenUntilWithdrawn(t *testing.T) {
	t.Parallel()
	s, path := approvedStand(t)
	approve(t, path, s.place, folderlist.Download)
	if _, err := s.step("a.txt", false); err != nil {
		t.Fatalf("a copy into an approved place: %v", err)
	}
	if err := rootfiles.WithdrawPlace(path, s.place); err != nil {
		t.Fatal(err)
	}
	if _, err := s.step("b.txt", false); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("a copy into a withdrawn place: %v", err)
	}
}

func TestAListOthersMayWriteApprovesNothing(t *testing.T) {
	t.Parallel()
	s, path := approvedStand(t)
	approve(t, path, s.place, folderlist.Download)
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := s.step("a.txt", false); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("a copy by a list others may write: %v", err)
	}
}

func requireFile(t *testing.T, path, content string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != content {
		t.Fatalf("%s holds %q, %v; want %q", path, got, err, content)
	}
}

func TestAStepGoesOnlyInTheModesThatTakeIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		mode folderlist.Mode
		op   string
		ok   bool
	}{
		{folderlist.Download, backupPut, false},
		{folderlist.Download, copyFile, true},
		{folderlist.Download, copyDel, true},
		{folderlist.Backup, copyDel, false},
		{folderlist.Backup, copyFile, false},
		{folderlist.Backup, backupPut, true},
		{folderlist.Stream, copyFile, false},
		{folderlist.Stream, copyDel, false},
		{folderlist.Stream, backupSum, false},
		{folderlist.Download, backupSum, true},
		{folderlist.Mirror, backupPut, true},
		{folderlist.Mirror, copyDel, true},
	} {
		s, path := approvedStand(t)
		s.put(t, map[string]string{"a.txt": "mine"})
		approve(t, path, s.place, c.mode)
		var err error
		switch c.op {
		case backupPut:
			_, err = s.backupStep(t, copyRequest{Op: backupPut, Rel: "a.txt", Dest: "a.txt"})
		case backupSum:
			_, err = s.backupStep(t, copyRequest{Op: backupSum, Rel: "a.txt"})
		case copyDel:
			_, _, err = s.th.copyStep(copyRequest{Op: copyDel, Root: s.place, Rel: "a.txt", Source: s.source})
		default:
			_, err = s.step("b.txt", false)
		}
		if refused := errors.Is(err, folderlist.ErrNotApproved); refused == c.ok {
			t.Errorf("%s at a place of %s: %v", c.op, c.mode.Name(), err)
		}
	}
}

func TestAPlaceOfAStreamAloneIsNeitherListedNorEmptied(t *testing.T) {
	t.Parallel()
	s, path := approvedStand(t)
	s.put(t, map[string]string{"mine.txt": "mine"})
	approve(t, path, s.place, folderlist.Stream)
	if _, err := s.backupStep(t, copyRequest{Op: backupList}); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("a list of a place of a stream alone: %v", err)
	}
	del := copyRequest{Op: copyDel, Root: s.place, Rel: "mine.txt", Source: s.source}
	if _, _, err := s.th.copyStep(del); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("a deletion at a place of a stream alone: %v", err)
	}
	requireFile(t, filepath.Join(s.place, "mine.txt"), "mine")

	approve(t, path, s.place, folderlist.Backup)
	if _, err := s.backupStep(t, copyRequest{Op: backupList}); err != nil {
		t.Fatalf("a list of a place of a backup turning stream: %v", err)
	}
	if _, _, err := s.th.copyStep(del); err != nil {
		t.Fatalf("a deletion at a place of a backup turning stream: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.place, "mine.txt")); !os.IsNotExist(err) {
		t.Fatalf("the file of a backup turning stream stays: %v", err)
	}
}
