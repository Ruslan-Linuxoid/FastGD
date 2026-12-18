package rootfiles_test

import (
	"encoding/json"
	"log/slog"
	"os"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func approvedAt(t *testing.T, path, place string) []folderlist.Mode {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var list []rootfiles.Place
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	var modes []folderlist.Mode
	for _, p := range list {
		if p.Target == place {
			modes = append(modes, p.Mode)
		}
	}
	return modes
}

func TestApprovalsNoChangeOfModeIsUnderWayForAreTakenOff(t *testing.T) {
	t.Parallel()
	places, place := placesStand(t)
	path := places.Path
	other, third := place+"-other", place+"-third"
	for _, pl := range []rootfiles.Place{{Target: place, Mode: folderlist.Download}, {Target: place},
		{Target: other, Mode: folderlist.Backup}, {Target: other},
		{Target: third, Mode: folderlist.Backup}, {Target: third, Mode: folderlist.Mirror}} {
		if _, err := rootfiles.ApprovePlace(path, pl); err != nil {
			t.Fatal(err)
		}
	}
	begun := rootfiles.Switch{Target: other, From: folderlist.Backup}
	if _, _, err := rootfiles.BeginSwitch(path, begun); err != nil {
		t.Fatal(err)
	}
	if err := rootfiles.TrimApprovals(path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	for at, want := range map[string][]folderlist.Mode{place: {folderlist.Stream},
		other: {folderlist.Backup, folderlist.Stream}, third: {folderlist.Mirror}} {
		if got := approvedAt(t, path, at); !slices.Equal(got, want) {
			t.Errorf("%s is approved for %q, want %q", at, got, want)
		}
	}
}

func TestAChangeOfModeIsApprovedAndBegunTogether(t *testing.T) {
	t.Parallel()
	places, place := placesStand(t)
	path := places.Path
	approve(t, path, place, folderlist.Backup)
	s := rootfiles.Switch{Target: place, From: folderlist.Backup, To: folderlist.Mirror}
	added, _, had, err := rootfiles.ApproveAndBegin(path, s)
	if err != nil || !added || had {
		t.Fatalf("the change is approved %v, found one under way %v, %v", added, had, err)
	}
	if err := rootfiles.TrimApprovals(path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if got := approvedAt(t, path, place); !slices.Equal(got, []folderlist.Mode{folderlist.Backup, folderlist.Mirror}) {
		t.Fatalf("after the start of the helper %s is approved for %q", place, got)
	}
}

func TestAChangeOfModeWhoseApprovalFailsIsNotBegun(t *testing.T) {
	t.Parallel()
	places, place := placesStand(t)
	path := places.Path
	approve(t, path, place, folderlist.Backup)
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	s := rootfiles.Switch{Target: place, To: folderlist.Mirror}
	if _, _, _, err := rootfiles.ApproveAndBegin(path, s); err == nil {
		t.Fatal("an approval into a list others may write went")
	}
	list, err := rootfiles.Journal{Path: rootfiles.JournalOf(path), Places: path}.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("after a failed approval the journal holds %v, %v", list, err)
	}
}
