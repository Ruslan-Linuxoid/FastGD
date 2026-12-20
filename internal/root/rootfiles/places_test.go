package rootfiles_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func placesStand(t *testing.T) (rootfiles.Places, string) {
	t.Helper()
	dir := t.TempDir()
	return rootfiles.Places{Path: filepath.Join(dir, "helper", "places.json"), Owner: os.Getuid()},
		filepath.Join(dir, "place")
}

func approve(t *testing.T, path, target string, mode folderlist.Mode) {
	t.Helper()
	if _, err := rootfiles.ApprovePlace(path, rootfiles.Place{Target: target, Mode: mode}); err != nil {
		t.Fatal(err)
	}
}

func rowsOf(rows ...folderlist.Row) func() ([]folderlist.Row, error) {
	return func() ([]folderlist.Row, error) { return rows, nil }
}

func tell(t *testing.T, path, mark string, load func() ([]folderlist.Row, error)) string {
	t.Helper()
	var log strings.Builder
	if err := rootfiles.TellOldPlaces(path, mark, load, slog.New(slog.NewTextHandler(&log, nil))); err != nil {
		t.Fatal(err)
	}
	return log.String()
}

func TestThePlacesOfTheOldListAreToldOnceAndNotApproved(t *testing.T) {
	t.Parallel()
	places, place := placesStand(t)
	path := places.Path
	old := rowsOf(folderlist.Row{Target: place, Mode: folderlist.Download, State: folderlist.Bound})
	mark := filepath.Join(t.TempDir(), "places.moved")
	if log := tell(t, path, mark, old); !strings.Contains(log, place) || !strings.Contains(log, "mount add") {
		t.Fatalf("the log tells of the old list:\n%s", log)
	}
	if err := places.Allows(place, folderlist.Download); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("a row of the old list is approved: %v", err)
	}
	requireAlone(t, mark)
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if log := tell(t, path, mark, old); log != "" {
		t.Fatalf("the old list is told again:\n%s", log)
	}
	unreadable := filepath.Join(t.TempDir(), "places.moved")
	tell(t, path, unreadable, func() ([]folderlist.Row, error) { return nil, errors.New("cut short") })
	if log := tell(t, path, unreadable, old); log != "" {
		t.Fatalf("the old list is told after a start that could not read it:\n%s", log)
	}
	approve(t, path, filepath.Join(filepath.Dir(place), "x"), folderlist.Stream)
	if log := tell(t, path, filepath.Join(t.TempDir(), "places.moved"), old); log != "" {
		t.Fatalf("the old list is told with root's list there:\n%s", log)
	}
}

func TestARefusedAddKeepsTheOtherApprovalsOfItsPlace(t *testing.T) {
	t.Parallel()
	places, place := placesStand(t)
	approve(t, places.Path, place, folderlist.Download)
	approve(t, places.Path, place, folderlist.Backup)
	if err := rootfiles.UnapprovePlace(places.Path, rootfiles.Place{Target: place, Mode: folderlist.Backup}); err != nil {
		t.Fatal(err)
	}
	if err := places.Allows(place, folderlist.Download); err != nil {
		t.Fatalf("the approval for another mode went: %v", err)
	}
	if err := places.Allows(place, folderlist.Backup); !errors.Is(err, folderlist.ErrNotApproved) {
		t.Fatalf("the approval taken off stays: %v", err)
	}
}

func requireAlone(t *testing.T, mark string) {
	t.Helper()
	if in, err := os.ReadDir(filepath.Dir(mark)); err != nil || len(in) != 1 || in[0].Name() != filepath.Base(mark) {
		t.Fatalf("the folder of the mark holds %v, %v; want the mark alone", in, err)
	}
}
