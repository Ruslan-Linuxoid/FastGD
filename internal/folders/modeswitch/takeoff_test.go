package modeswitch

import (
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type takenSteps struct {
	foldercopy.StepTaker

	taken *[]string
}

func (s takenSteps) Step(step roothelper.CopyStep) (string, error) {
	*s.taken = append(*s.taken, step.Rel)
	return "", nil
}

func TestAFileOfTheOwnerNamedAsTheHelpersStaysAtThePlace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := folderlist.Open(dir, filepath.Join(dir, "mnt"), true, slog.New(slog.DiscardHandler))
	var taken []string
	m := New(l, foldercopy.New(l, takenSteps{taken: &taken}, nil, nil), nil, actionqueue.New(), nil, nil)
	r := folderlist.Row{Target: filepath.Join(dir, "a"), Mode: folderlist.Mirror, ToStream: true, Step: StepEmptying}
	none := func(roothelper.LocalEntry) (bool, string) { return false, "" }
	for rel, stays := range map[string]bool{".fastgd-ABCDEFGH2345": false, ".fastgd-gone-1-2": false,
		".fastgd-notes.txt": true} {
		taken = nil
		left, err := m.takeOff(r, "src", roothelper.LocalEntry{Rel: rel}, none, false)
		if err != nil || left != stays || (len(taken) == 0) != stays {
			t.Errorf("%s: stays %v, taken %v, err %v; want it to stay: %v", rel, left, taken, err, stays)
		}
	}
}

type refusedSteps struct {
	foldercopy.StepTaker

	err error
}

func (s refusedSteps) Step(step roothelper.CopyStep) (string, error) {
	if step.Dir {
		return "", s.err
	}
	return "", nil
}

func TestAFolderOfADownloadStaysOnlyForWhatTheOwnerKeepsInIt(t *testing.T) {
	t.Parallel()
	notEmpty := roothelper.Refusal("the folder stays", roothelper.CodeNotEmpty)
	left, failed := takeOffDownload(t, notEmpty, []roothelper.LocalEntry{{Rel: "kept", Dir: true}, {Rel: "kept/own.txt"}})
	if !left || failed {
		t.Errorf("a folder that holds the owner's: stays %v, failed %v; want it to stay unfailed", left, failed)
	}
	left, failed = takeOffDownload(t, notEmpty,
		[]roothelper.LocalEntry{{Rel: "empty", Dir: true}, {Rel: "empty/copy.txt"}})
	if !left || !failed {
		t.Errorf("a folder that holds nothing: stays %v, failed %v; want it to stay and fail", left, failed)
	}
}

func TestAFolderThatFailsForAnotherCauseFailsTheEmptying(t *testing.T) {
	t.Parallel()
	left, failed := takeOffDownload(t, errors.New("permission denied"),
		[]roothelper.LocalEntry{{Rel: "kept", Dir: true}, {Rel: "kept/own.txt"}})
	if !left || !failed {
		t.Errorf("stays %v, failed %v; want it to stay and fail", left, failed)
	}
}

func takeOffDownload(t *testing.T, refusal error, entries []roothelper.LocalEntry) (left, failed bool) {
	t.Helper()
	dir := t.TempDir()
	l := folderlist.Open(dir, filepath.Join(dir, "mnt"), true, slog.New(slog.DiscardHandler))
	m := New(l, foldercopy.New(l, refusedSteps{err: refusal}, nil, nil), nil, actionqueue.New(), nil, nil)
	r := folderlist.Row{Target: filepath.Join(dir, "a"), Mode: folderlist.Download, ToStream: true, Step: StepEmptying}
	l.Lock()
	err := l.Append(r)
	l.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	ours := func(e roothelper.LocalEntry) (bool, string) { return e.Rel != "kept/own.txt", "" }
	never := func() error { return nil }
	left, failed, _ = m.takeAllOff(r, "src", entries, ours, never)
	return left, failed
}
