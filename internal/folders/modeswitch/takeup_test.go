package modeswitch

import (
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type doneJournal struct{ done []string }

func (*doneJournal) SwitchStep(string, string) error { return nil }

func (j *doneJournal) SwitchDone(target string, _ folderlist.Mode) error {
	j.done = append(j.done, target)
	return nil
}

func (*doneJournal) Switches() ([]rootfiles.Switch, error) { return nil, nil }

func takenUp(t *testing.T, row folderlist.Row, to folderlist.Mode) ([]folderlist.Row, []string) {
	t.Helper()
	dir := t.TempDir()
	l := folderlist.Open(dir, filepath.Join(dir, "mnt"), true, slog.New(slog.DiscardHandler))
	if row.Target != "" {
		l.Lock()
		err := l.Append(row)
		l.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	j := &doneJournal{}
	m := New(l, foldercopy.New(l, nil, nil, nil), nil, actionqueue.New(), j, nil)
	if err := m.takeUp(rootfiles.Switch{Target: "/p", To: to}); err != nil {
		t.Fatal(err)
	}
	return l.RowsNow(), j.done
}

func TestAChangeTakenUpAfterItsEndEnds(t *testing.T) {
	t.Parallel()
	rows, done := takenUp(t, folderlist.Row{}, folderlist.Mirror)
	if len(rows) != 0 || !slices.Equal(done, []string{"/p"}) {
		t.Errorf("a change of a place gone: the list %+v, ended %q", rows, done)
	}
	row := folderlist.Row{Target: "/p", Mode: folderlist.Mirror, State: folderlist.Bound, Step: StepSaving}
	rows, done = takenUp(t, row, folderlist.Mirror)
	if len(rows) != 1 || rows[0].Step != "" || !slices.Equal(done, []string{"/p"}) {
		t.Errorf("a change of a place in its mode: the list %+v, ended %q", rows, done)
	}
}

func TestAChangeOfAPlaceNotBoundWaits(t *testing.T) {
	t.Parallel()
	row := folderlist.Row{Target: "/p", Mode: folderlist.Mirror, State: folderlist.Pending}
	rows, done := takenUp(t, row, folderlist.Stream)
	if len(rows) != 1 || rows[0] != row || len(done) != 0 {
		t.Errorf("the list %+v, ended %q; want the row as it was and no end", rows, done)
	}
}

func TestAChangeIntoAStreamIsTakenUpByTheMark(t *testing.T) {
	t.Parallel()
	row := folderlist.Row{Target: "/p", Mode: folderlist.Mirror, State: folderlist.Bound}
	rows, done := takenUp(t, row, folderlist.Stream)
	if len(rows) != 1 || !rows[0].ToStream || len(done) != 0 {
		t.Errorf("the list %+v, ended %q; want the row on its way to a stream", rows, done)
	}
	row.ToStream = true
	if rows, _ := takenUp(t, row, folderlist.Stream); len(rows) != 1 || rows[0] != row {
		t.Errorf("a row on its way already: the list %+v", rows)
	}
}
