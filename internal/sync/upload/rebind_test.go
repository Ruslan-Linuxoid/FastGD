package upload

import (
	"maps"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestItemWithAKeyOfItsOwnTakesAFileID(t *testing.T) {
	t.Parallel()
	s, r := openRows(t)
	dir := made(t, s, drivekinds.KindDir, "root", "dir")
	if !drivekinds.IsLocalKey(dir.ID) {
		t.Fatalf("with no fileId in store a folder was made as %q", dir.ID)
	}
	file := made(t, s, drivekinds.KindFile, dir.ID, "f.txt")
	if !drivekinds.IsLocalKey(file.ID) || file.ID == dir.ID {
		t.Fatalf("with no fileId in store a file was made as %q", file.ID)
	}
	file = requireFolderTakesAFileID(t, s, dir, file)
	key := file.ID
	if err := Rebind(s, file, "1file"); err != nil {
		t.Fatal(err)
	}
	if left := shelfOf(t, s); len(left) != 1 || left["1file"] != key {
		t.Fatalf("the journal holds %v, want the file's fileId by its key", left)
	}
	if ops := opsOf(t, r, file.Ino); len(ops) != 1 {
		t.Fatalf("the file that took a fileId has the operations %+v", ops)
	}
}

func requireFolderTakesAFileID(t *testing.T, s *database.Store, dir, file stored.Item) stored.Item {
	t.Helper()
	if err := Rebind(s, dir, "1dir"); err != nil {
		t.Fatal(err)
	}
	now, err := s.ByIno(dir.Ino)
	if err != nil || now.ID != "1dir" {
		t.Fatalf("the folder has the fileId %q: %v", now.ID, err)
	}
	if file, err = s.ByIno(file.Ino); err != nil || file.Parent != "1dir" {
		t.Fatalf("the file in the folder names the folder %q: %v", file.Parent, err)
	}
	if p, err := s.Path(file.ID); err != nil || p != "My Drive/dir/f.txt" {
		t.Fatalf("the mount shows the file at %q: %v", p, err)
	}
	if left := shelfOf(t, s); len(left) != 0 {
		t.Fatalf("a folder, which has no content, is in the journal: %v", left)
	}
	return file
}

func shelfOf(t *testing.T, s *database.Store) map[string]string {
	t.Helper()
	rows, err := s.Read().Query(`SELECT took, had FROM shelf`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var took, had string
		if err := rows.Scan(&took, &had); err != nil {
			t.Fatal(err)
		}
		out[took] = had
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestItemsOfAFolderKeepTheirNamesWhenItGetsItsFileID(t *testing.T) {
	t.Parallel()
	s, _ := openRows(t)
	folder := stored.Item{ID: "key", Kind: drivekinds.KindDir, Mime: drivekinds.MimeFolder, Name: "made here",
		Parent: "root"}
	in := func(sec int64, id string) stored.Item {
		return stored.Item{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: "x.txt", Parent: "key",
			Ctime: time.Unix(sec, 0)}
	}

	for _, items := range [][]stored.Item{{folder, in(20, "a")}, {in(10, "b")}} {
		if err := s.PutItems(items); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{"x.txt": "a", "x (1).txt": "b"}
	requireShown(t, s, "key", want)
	folder, err := s.ByID("key")
	if err != nil {
		t.Fatal(err)
	}
	if err := Rebind(s, folder, "fileid"); err != nil {
		t.Fatal(err)
	}
	requireShown(t, s, "fileid", want)
}

func requireShown(t *testing.T, s *database.Store, parent string, want map[string]string) {
	t.Helper()
	kids, err := s.Children(parent)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, k := range kids {
		got[k.Display] = k.ID
	}
	if !maps.Equal(got, want) {
		t.Fatalf("the folder shows %v, want %v", got, want)
	}
}
