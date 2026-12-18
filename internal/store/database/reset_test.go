package database

import "testing"

func TestAResetThatFailsLeavesAll(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, file("a", "root", "a.txt"))
	seedPiecesOfTwoFiles(t, s)
	if _, err := s.w.Exec(`CREATE TRIGGER refuse_reset BEFORE DELETE ON items
		BEGIN SELECT RAISE(ABORT, 'the disk is full'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetItems(); err == nil {
		t.Fatal("scenario not built: the reset went through")
	}
	var pieces int
	if err := s.r.QueryRow(`SELECT count(*) FROM pieces`).Scan(&pieces); err != nil {
		t.Fatal(err)
	}
	if pieces != 5 {
		t.Errorf("a failed reset leaves %d pieces of 5", pieces)
	}
}
