package linkedfolders_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestAStreamShowsNoRefusalOfACopy(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	m := s.manager(t, true, &fakeBinder{})
	if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
		t.Fatal(err)
	}
	m.RefuseCopy(s.place("docs"))
	rows, err := m.List(t.Context())
	if err != nil || len(rows) != 1 || rows[0].State != folderlist.Bound || rows[0].Reason != "" {
		t.Errorf("the list shows %+v, %v; want the stream bound", rows, err)
	}
}
