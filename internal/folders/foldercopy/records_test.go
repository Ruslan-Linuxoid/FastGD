package foldercopy

import (
	"crypto/md5"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestAnOldRecordOfAFileDeletedInDriveTakesItOffAnOpenPlace(t *testing.T) {
	t.Parallel()
	for sealedBy, want := range map[string]action{"": {do: delAtPlace}, "vault": {do: keep}} {
		dir, row := t.TempDir(), folderlist.Row{Mode: folderlist.Mirror, Folder: "vault", Target: "/srv/place"}
		old := map[string]kept{"a.txt": {seen: leftSeen, MD5: md5A}}
		if err := folderlist.SaveState(folderlist.StateFile(dir, row.Target), old); err != nil {
			t.Fatal(err)
		}
		had, err := loadKept(dir, row, sealedFolder(sealsOf{by: sealedBy}, row))
		if err != nil {
			t.Fatal(err)
		}
		rec := had["a.txt"]
		if got := decideMirror(pair{l: asLeft, rec: &rec, sum: md5A}.item()); got.do != want.do {
			t.Errorf("sealed by %q: the record %+v decides %v, want %v", sealedBy, rec, got.do, want.do)
		}
	}
}

func TestAFolderOfNoMountIsTakenAsSealed(t *testing.T) {
	t.Parallel()
	if !sealedFolder(nil, folderlist.Row{Folder: "f"}) {
		t.Error("a folder of no mount is taken as open")
	}
}

func TestAnOldRecordOfASealedFolderTakesNoContentOnItsWays(t *testing.T) {
	t.Parallel()
	mount := t.TempDir()
	if err := os.WriteFile(filepath.Join(mount, "a.txt"), []byte("open"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum([]byte("open"))
	open := hex.EncodeToString(sum[:])
	list := folderlist.Open(t.TempDir(), mount, false, slog.New(slog.DiscardHandler))
	row := folderlist.Row{Mode: folderlist.Mirror, Folder: "vault", Target: "/srv/place"}
	if err := list.Append(row); err != nil {
		t.Fatal(err)
	}
	if err := saveKept(list.Dir(), row, map[string]kept{"a.txt": {seen: leftSeen, MD5: md5B}}); err != nil {
		t.Fatal(err)
	}
	folders := sealsOf{by: "vault"}
	c := New(list, sumsAt{sum: open}, nil, nil)
	c.Mounted(folders)
	p, ok := c.newPass(t.Context(), folders, row)
	if !ok {
		t.Fatal("no pass of the mirror")
	}
	if got := p.had["a.txt"].Content; got != "" {
		t.Errorf("the pass takes the record with the content %q, want none", got)
	}
	holds, err := c.Holds(row, mount)
	if err != nil {
		t.Fatal(err)
	}
	if held, told := holds(*asLeft); !held || told != open {
		t.Errorf("the file the mirror left is held: %v with %q, want true with the md5 of the mount", held, told)
	}
}

type sealsOf struct {
	Mount

	by string
}

func (s sealsOf) SealedBy(string) string { return s.by }

func (sealsOf) Folder(string) (folderlist.Folder, error) { return folderlist.Folder{Ino: 1}, nil }

func (sealsOf) CopyTree(string) ([]folderlist.CopyEntry, error) { return nil, nil }

func (sealsOf) ReadOnly() bool { return false }
