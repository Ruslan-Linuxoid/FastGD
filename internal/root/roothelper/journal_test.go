package roothelper

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func journalStand(t *testing.T) (*testHelper, string) {
	t.Helper()
	th := newTestHelper(t)
	th.placesPath = filepath.Join(t.TempDir(), "root", "places.json")
	place := filepath.Join(th.outside, "place")
	approved := rootfiles.Place{Target: place, Mode: folderlist.Download}
	if _, err := rootfiles.ApprovePlace(th.placesPath, approved); err != nil {
		t.Fatal(err)
	}
	return th, place
}

func approvedAt(t *testing.T, th *testHelper, place string) []folderlist.Mode {
	t.Helper()
	data, err := os.ReadFile(th.placesPath)
	if err != nil {
		t.Fatal(err)
	}
	var list []rootfiles.Place
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	var modes []folderlist.Mode
	for _, pl := range list {
		if pl.Target == place {
			modes = append(modes, pl.Mode)
		}
	}
	return modes
}

func TestTheJournalKeepsAChangeOfModeUntilItsEnd(t *testing.T) {
	t.Parallel()
	th, place, began := begunStand(t)
	for _, step := range []string{"sending", "emptying"} {
		if _, err := kept(th).answer(switchRequest{Op: switchStep, Target: place, Step: step}); err != nil {
			t.Fatal(err)
		}
		rep, err := kept(th).answer(switchRequest{Op: switchList})
		want := began
		want.Step = step
		if err != nil || !slices.Equal(rep.Switches, []rootfiles.Switch{want}) {
			t.Fatalf("after the step %s the journal holds %+v: %v, want %+v", step, rep.Switches, err, want)
		}
	}
	if got := approvedAt(t, th, place); len(got) != 2 {
		t.Fatalf("while the change is under way the place is approved for %q, want both modes", got)
	}
	if _, err := kept(th).answer(switchRequest{Op: switchDone, Target: place}); err != nil {
		t.Fatal(err)
	}
	rep, err := kept(th).answer(switchRequest{Op: switchList})
	if err != nil || len(rep.Switches) != 0 {
		t.Errorf("after its end the change is in the journal: %+v, %v", rep.Switches, err)
	}
	if got := approvedAt(t, th, place); !slices.Equal(got, []folderlist.Mode{folderlist.Stream}) {
		t.Errorf("after the end the place is approved for %q, want the stream alone", got)
	}
}

func TestTheJournalEndsTheChangeRootBeganAlone(t *testing.T) {
	t.Parallel()
	th, place, began := begunStand(t)
	if _, err := kept(th).answer(switchRequest{Op: switchStep, Target: place, Step: "emptying"}); err != nil {
		t.Fatal(err)
	}
	if _, err := kept(th).answer(switchRequest{Op: switchDone, Target: place, To: folderlist.Mirror}); !errors.Is(err,
		rootfiles.ErrNoSwitch) || len(approvedAt(t, th, place)) != 2 {
		t.Fatalf("the end of a change to another mode gave %v, and the place is approved for %q", err,
			approvedAt(t, th, place))
	}
	if _, _, err := rootfiles.BeginSwitch(th.placesPath, began); err != nil {
		t.Fatal(err)
	}
	if rep, _ := kept(th).answer(switchRequest{Op: switchList}); len(rep.Switches) != 1 ||
		rep.Switches[0].Step != "emptying" {
		t.Fatalf("the same change begun again is kept as %+v, want its step kept", rep.Switches)
	}
}

func TestTheJournalTakesNothingRootDidNotBegin(t *testing.T) {
	t.Parallel()
	th, place := journalStand(t)
	for _, req := range []switchRequest{{Op: switchStep, Target: place, Step: "emptying"},
		{Op: switchDone, Target: place}} {
		if _, err := kept(th).answer(req); !errors.Is(err, rootfiles.ErrNoSwitch) {
			t.Errorf("the request %+v of a change root did not begin gave %v", req, err)
		}
	}
	begun := rootfiles.Switch{Target: place, From: folderlist.Download}
	if _, _, err := rootfiles.BeginSwitch(th.placesPath, begun); err != nil {
		t.Fatal(err)
	}
	if _, err := kept(th).answer(switchRequest{Op: switchStep, Target: place, Step: "Any thing"}); err == nil {
		t.Error("a step that is no word of small letters was noted")
	}
	if got := approvedAt(t, th, place); !slices.Equal(got, []folderlist.Mode{folderlist.Download}) {
		t.Errorf("the place is approved for %q, want the download as root left it", got)
	}
}

type keptJournal rootfiles.Journal

func (k keptJournal) answer(req switchRequest) (reply, error) {
	return answerJournal(rootfiles.Journal(k), req)
}

func kept(th *testHelper) keptJournal {
	return keptJournal{Path: rootfiles.JournalOf(th.placesPath), Places: th.placesPath}
}

func begunStand(t *testing.T) (th *testHelper, place string, began rootfiles.Switch) {
	t.Helper()
	th, place = journalStand(t)
	if _, err := rootfiles.ApprovePlace(th.placesPath, rootfiles.Place{Target: place}); err != nil {
		t.Fatal(err)
	}
	began = rootfiles.Switch{Target: place, From: folderlist.Download, To: folderlist.Stream}
	if _, _, err := rootfiles.BeginSwitch(th.placesPath, began); err != nil {
		t.Fatal(err)
	}
	return th, place, began
}
