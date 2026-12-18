package drivechanges_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func (s *stand) clearRevisions() {
	s.t.Helper()
	s.close()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "meta.db"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer db.Close()

	for _, trigger := range []string{"items_changed", "items_made", "items_gone", "items_renamed"} {
		if _, err := db.ExecContext(context.Background(), `DROP TRIGGER IF EXISTS `+trigger); err != nil {
			s.t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(context.Background(), `UPDATE items SET rev = ''`); err != nil {
		s.t.Fatal(err)
	}
}

func TestTreeReadWithOtherFieldsWaitsForTheNetwork(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.WriteFile(s.emu.Root(), "old.txt", []byte("old"))
		s.start()
		rev := s.mustAt("old.txt").Rev
		s.clearRevisions()
		s.fields = "another set"
		s.emu.SetOffline(true)
		s.open()
		if err := s.RereadTree(context.Background()); err != nil {
			t.Fatalf("the reading anew without the network failed: %v", err)
		}
		if it := s.mustAt("old.txt"); it.Rev != "" {
			t.Fatalf("scenario not built: without the network the item has the revision %q", it.Rev)
		}
		s.emu.SetOffline(false)
		if err := s.RereadTree(context.Background()); err != nil {
			t.Fatal(err)
		}
		if it := s.mustAt("old.txt"); it.Rev != rev {
			t.Fatalf("after the reading anew with the network the item has the revision %q, want %q", it.Rev, rev)
		}
	})
}
