package linkedfolders_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
)

func TestACopyEmptyingOnItsWayToAStreamShowsARefusalOfItsPlace(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	row := folderlist.Row{Folder: s.docs, Target: s.place("docs"), Mode: folderlist.Mirror, State: folderlist.Bound,
		ToStream: true, Step: modeswitch.StepEmptying}
	if err := folderlist.Save(s.dir, []folderlist.Row{row}); err != nil {
		t.Fatal(err)
	}
	m := s.manager(t, true, &fakeBinder{})
	m.RefuseCopy(row.Target)
	rows, err := m.List(t.Context())
	if err != nil || len(rows) != 1 || rows[0].State != folderlist.NotApproved || rows[0].Reason == "" {
		t.Errorf("the list shows %+v, %v; want the copy not approved", rows, err)
	}
}
