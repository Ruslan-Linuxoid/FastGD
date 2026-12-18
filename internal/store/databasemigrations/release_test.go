package databasemigrations

import (
	"crypto/sha256"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestADatabaseOfTheFirstReleaseIsRefusedUntouched(t *testing.T) {
	t.Parallel()
	path := fixture(t, "v0.0.1.db")
	before := sum(t, path)
	s, err := Open(path)
	if err == nil {
		s.Close()
		t.Fatal("the database of the first release opens")
	}
	want := path + " has schema 25, this build needs 31: delete it to reload from Drive; the content of files that " +
		"did not reach Drive then stays in content under their fileIds until the cache needs its room"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("the refusal is %q, want %q in it", err, want)
	}
	if sum(t, path) != before {
		t.Fatal("the refused database changed")
	}
}

func TestADatabaseOfTheSecondReleaseIsUpgraded(t *testing.T) {
	t.Parallel()
	path := fixture(t, "v0.0.2.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if top, err := s.ByIno(stored.RootIno); err != nil || top.ID != drivekinds.TopID {
		t.Fatalf("the root of the mount is %+v, %v", top, err)
	}
	if root, err := s.ByID("root"); err != nil || root.Parent != drivekinds.TopID {
		t.Fatalf("My Drive is %+v, %v; want it under the root of the mount", root, err)
	}
	if p, err := s.Path("f1"); err != nil || p != "My Drive/docs/a.txt" {
		t.Fatalf("the file shows at %q, %v", p, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if v := schemaAt(t, path); v != schemaV31 {
		t.Fatalf("the schema is %d, want %d", v, schemaV31)
	}
}

func TestTheRootTheSecondReleaseRecordedReads(t *testing.T) {
	t.Parallel()
	s, err := Open(fixture(t, "v0.0.2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if root, err := statekeys.ReadRoot(s.Read()); err != nil || root != "root" {
		t.Fatalf("the root of My Drive the release recorded reads %q, %v", root, err)
	}
}

func TestADatabaseOfSchema30TellsNoFileChangedByAResealAlone(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutItems([]stored.Item{{ID: "f1", Kind: drivekinds.KindFile, Name: "a.txt",
		Parent: "root"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	asSchema30(t, path)
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	it, err := s.ByID("f1")
	if err != nil || it.ResealOnly {
		t.Fatalf("after the upgrade the file is %+v, %v; want it there, changed by no reseal", it, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if v := schemaAt(t, path); v != schemaV31 {
		t.Fatalf("the schema is %d, want %d", v, schemaV31)
	}
}

func asSchema30(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{`ALTER TABLE items DROP COLUMN reseal_only`, `PRAGMA user_version = 30`} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
}

func schemaAt(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v int
	if err := db.QueryRowContext(t.Context(), `PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "meta.db")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func sum(t *testing.T, path string) [sha256.Size]byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(b)
}
