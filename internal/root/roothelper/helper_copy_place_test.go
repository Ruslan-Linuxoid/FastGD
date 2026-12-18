package roothelper

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestACopyIsMadeInAFolderOfTheOwnerAlone(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.th.owner = os.Getuid() + 1
	s.place = filepath.Join(s.th.outside, "new")
	if _, err := s.step("a.txt", true); err == nil || !strings.Contains(err.Error(), "made in") {
		t.Fatalf("a copy made in a folder of another user: %v", err)
	}
	if _, _, err := s.th.checkPlace(s.place, s.source); err == nil {
		t.Fatal("the check let a copy be made in a folder of another user")
	}
	if _, err := os.Stat(s.place); !os.IsNotExist(err) {
		t.Fatalf("the place was made: %v", err)
	}
}

func TestACopyFollowsNoLinkAboveItsPlace(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	away := filepath.Join(s.th.outside, "away")
	if err := os.Mkdir(away, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(away, filepath.Join(s.th.outside, "home")); err != nil {
		t.Fatal(err)
	}
	s.place = filepath.Join(s.th.outside, "home", "Copy")
	if _, err := s.step("a.txt", true); err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("a copy through a link above its place: %v", err)
	}
	if names, _ := os.ReadDir(away); len(names) != 0 {
		t.Fatalf("the copy went where the link leads: %v", names)
	}
	if _, placed, err := s.th.checkPlace(s.place, s.source); err != nil || placed != filepath.Join(away, "Copy") {
		t.Fatalf("the check of a place behind a link gave %q, %v", placed, err)
	}
	if names, _ := os.ReadDir(away); len(names) != 0 {
		t.Fatalf("the copy went where the link leads: %v", names)
	}
}

func TestAPipeAtTheCopyHoldsNothingBack(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.put(t, map[string]string{"keep.txt": "k"})
	if err := syscall.Mkfifo(filepath.Join(s.place, "a.txt"), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if got, err := s.step("a.txt", false); err != nil || got != "a (1).txt" {
			t.Errorf("a copy next to a pipe went to %q, %v", got, err)
		}
		if _, err := s.step("a.txt", true); err == nil {
			t.Error("a copy took the place of a pipe")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a pipe at the copy held the step back")
	}
}

func TestTheCheckOfAPlaceTellsTheRoom(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	if free, _, err := s.th.checkPlace(s.place, s.source); err != nil || free <= 0 {
		t.Fatalf("the check of a place to make: %d, %v", free, err)
	}
	s.put(t, map[string]string{"keep.txt": "k"})
	if free, _, err := s.th.checkPlace(s.place, s.source); err != nil || free <= 0 {
		t.Fatalf("the check of a place there: %d, %v", free, err)
	}
}

func TestACheckRefusedTellsNothingOfWhatRootSees(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.th.owner = os.Getuid() + 1
	closed := filepath.Join(s.th.outside, "root")
	if err := os.MkdirAll(filepath.Join(closed, "secret-project"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(closed, "secret-project"), filepath.Join(closed, "link")); err != nil {
		t.Fatal(err)
	}
	answers := make([]string, 0, 3)
	for _, name := range []string{"secret-project", "no-such", "link"} {
		target := filepath.Join(closed, name, "Copy")
		rep, err := s.th.answerCheck(copyRequest{Op: copyCheck, Root: target, Rel: ".", Source: s.source})
		if err == nil || rep.Path != "" {
			t.Fatalf("the check of %s answered %+v, %v", target, rep, err)
		}
		answers = append(answers, strings.ReplaceAll(err.Error(), target, "<place>"))
	}
	if answers[0] != answers[1] || answers[1] != answers[2] {
		t.Fatalf("the answers differ by what root sees:\n%s", strings.Join(answers, "\n"))
	}
}
