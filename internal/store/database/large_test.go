package database

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/schema"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func planOf(t *testing.T, s *Store, query string, args ...any) string {
	t.Helper()
	rows, err := s.r.Query(`EXPLAIN QUERY PLAN `+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return plan.String()
}

func TestQueriesOfALargeDatabaseReadTheirIndexes(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	if plan := planOf(t, s, dirtyIDs); !strings.Contains(plan, "USING COVERING INDEX items_dirty") {
		t.Errorf("the dirty files are found by\n%s", plan)
	}
}

func TestDirtyIDs(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, dir("a", "root", "a"), dir("b", "a", "b"), dir("c", "b", "c"),
		stored.Item{ID: "f", Name: "f", Parent: "c"},
		stored.Item{ID: "clean", Name: "clean", Parent: "root"})
	changed := made(t, s, drivekinds.KindFile, "root", "changed")
	if err := markDirty(s, changed.Ino); err != nil {
		t.Fatal(err)
	}
	ids, err := s.Content().DirtyIDs()
	if err != nil || !slices.Equal(ids, []string{changed.ID}) {
		t.Fatalf("the dirty files are %v, %v; want the changed one alone", ids, err)
	}
}

func TestReplacePiecesWritesOnlyWhatDiffers(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	seedPiecesOfTwoFiles(t, s)
	written := totalChanges(t, s)

	want := []stored.Piece{{Off: 0, Len: 20}, {Off: 40, Len: 10}, {Off: 60, Len: 5}}
	if err := s.Content().ReplacePieces(7, want); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Content().Pieces(7); err != nil || !slices.Equal(got, want) {
		t.Fatalf("the pieces are %v, %v; want %v", got, err, want)
	}
	if err := s.Content().ReplacePieces(7, []stored.Piece{{Off: 0, Len: 20}, {Off: 0, Len: 20}}); err == nil {
		t.Fatal("a piece that comes twice is taken")
	}
	if got, err := s.Content().Pieces(8); err != nil || !slices.Equal(got, []stored.Piece{{Off: 0, Len: 10}}) {
		t.Fatalf("the pieces of another file are %v, %v", got, err)
	}

	if after := totalChanges(t, s); after-written != 5 {
		t.Fatalf("the replacement wrote %d records, want 5", after-written)
	}
}

func seedPiecesOfTwoFiles(t *testing.T, s *Store) {
	t.Helper()
	for _, p := range []stored.Piece{{Off: 0, Len: 10}, {Off: 10, Len: 10}, {Off: 40, Len: 10}, {Off: 90, Len: 10}} {
		if err := s.Content().AddPiece(7, p.Off, p.Len); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Content().AddPiece(8, 0, 10); err != nil {
		t.Fatal(err)
	}
}

func totalChanges(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.w.QueryRow(`SELECT total_changes()`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func sessionOfItem(t *testing.T, s *Store, it stored.Item) string {
	t.Helper()
	return sessionAt(t, s, it.Ino)
}

func sessionAt(t *testing.T, s *Store, ino stored.Ino) string {
	t.Helper()
	var address string
	err := s.r.QueryRow(`SELECT address FROM upload_sessions WHERE ino = ?`, ino).Scan(&address)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	return address
}

func itemWithASession(t *testing.T, s *Store, name string) stored.Item {
	t.Helper()
	it := made(t, s, drivekinds.KindFile, "root", name)
	if err := markDirty(s, it.Ino); err != nil {
		t.Fatal(err)
	}
	if _, err := s.w.Exec(`INSERT INTO upload_sessions(ino, address, name, parent, mtime) VALUES (?, ?, '', '', 0)`,
		it.Ino, "https://upload/"+name); err != nil {
		t.Fatal(err)
	}
	if sessionOfItem(t, s, it) == "" {
		t.Fatal("scenario not built: no session")
	}
	return it
}

func TestUploadSessionGoesWithTheChangeOfItsFile(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	cleaned, removed, kept := itemWithASession(t, s, "cleaned"), itemWithASession(t, s, "removed"),
		itemWithASession(t, s, "kept")
	requireSessionsGoWithTheirFiles(t, s, cleaned, removed, kept)
	requireStraySessionGoesAtTheOpen(t, s, kept)
}

func requireSessionsGoWithTheirFiles(t *testing.T, s *Store, cleaned, removed, kept stored.Item) {
	t.Helper()
	if _, err := s.w.Exec(`UPDATE items SET dirty = 0 WHERE ino = ?`, cleaned.Ino); err != nil {
		t.Fatal(err)
	}
	if _, err := s.w.Exec(`DELETE FROM items WHERE ino = ?`, removed.Ino); err != nil {
		t.Fatal(err)
	}
	if sessionOfItem(t, s, cleaned) != "" || sessionOfItem(t, s, removed) != "" || sessionOfItem(t, s, kept) == "" {
		t.Fatalf("sessions: of a cleaned file %q, of a removed one %q, of one still changed %q",
			sessionOfItem(t, s, cleaned), sessionOfItem(t, s, removed), sessionOfItem(t, s, kept))
	}
}

func requireStraySessionGoesAtTheOpen(t *testing.T, s *Store, kept stored.Item) {
	t.Helper()
	if _, err := s.w.Exec(`INSERT INTO upload_sessions(ino, address, name, parent, mtime) VALUES (999, ` +
		`'https://upload/stray', '', '', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.w.Exec(schema.SQL); err != nil {
		t.Fatal(err)
	}
	if stray := sessionAt(t, s, 999); stray != "" || sessionOfItem(t, s, kept) == "" {
		t.Fatalf("after the schema runs, a stray session is %q and the kept one %q", stray, sessionOfItem(t, s, kept))
	}
}
