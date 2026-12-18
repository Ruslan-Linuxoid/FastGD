package lostfound_test

import (
	"log/slog"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func exec(t *testing.T, s *database.Store, query string, args ...any) {
	t.Helper()
	if err := s.InTx("test", func(tx database.Tx) error {
		_, err := tx.Exec(query, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDropNotesForgetsTheNotesInALoop(t *testing.T) {
	t.Parallel()
	s := store(t)
	notes := make([]stored.Item, 0, 4)
	for _, id := range []string{"n1", "n2", "n3", "kept"} {
		notes = append(notes, stored.Item{ID: id, Kind: drivekinds.KindFile, Name: id, Parent: "root"})
	}
	if err := s.PutItems(notes); err != nil {
		t.Fatal(err)
	}
	ino := map[string]stored.Ino{}
	for _, it := range notes {
		got, err := s.ByID(it.ID)
		if err != nil {
			t.Fatal(err)
		}
		ino[it.ID] = got.Ino
		exec(t, s, `UPDATE items SET note_for = 1 WHERE ino = ?`, got.Ino)
	}
	exec(t, s, `UPDATE items SET trashed = 1 WHERE ino IN (?, ?)`, ino["n1"], ino["kept"])

	next := map[stored.Ino]stored.Ino{ino["n1"]: ino["n2"], ino["n2"]: ino["n3"]}
	depth, in, forgot := 0, 0, []stored.Ino{}
	lostfound.DropNotes(s, slog.New(slog.DiscardHandler), func(n stored.Ino) bool {
		in++
		depth = max(depth, in)
		defer func() { in-- }()
		if n == ino["kept"] {
			return false
		}
		exec(t, s, `DELETE FROM items WHERE ino = ?`, n)
		if to, ok := next[n]; ok {
			exec(t, s, `UPDATE items SET trashed = 1 WHERE ino = ?`, to)
		}
		forgot = append(forgot, n)
		return true
	})
	if len(forgot) != 3 || depth != 1 {
		t.Fatalf("DropNotes forgot %v, %d calls deep; want the three notes one at a time", forgot, depth)
	}
}
