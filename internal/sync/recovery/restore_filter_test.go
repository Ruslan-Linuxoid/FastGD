package recovery_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

func TestARestoreBringsBackOnlyWhatHadNotReachedDrive(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	file := func(id, name string) stored.Item {
		return stored.Item{ID: id, Kind: drivekinds.KindFile, Name: name, Parent: "root", Size: 5}
	}
	s := tree(t, recovery.DBPath(from), false, file(fileID, "a.txt"), file("1fileOfDriveHeldAsItIsXYZ", "b.txt"),
		file("1noteOfLostAndFoundBesideAFile", "a.txt (note).txt"))
	err := s.InTx("changed here", func(tx database.Tx) error {
		if _, err := tx.Exec(`UPDATE items SET dirty = 1 WHERE id = ?`, fileID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE items SET r_exists = 0, lost = 1, note_for = 1 WHERE id = ?`,
			"1noteOfLostAndFoundBesideAFile")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{fileID, "1fileOfDriveHeldAsItIsXYZ", "1noteOfLostAndFoundBesideAFile"} {
		src := contentcache.PathIn(recovery.ContentDir(from), id)
		if err := os.MkdirAll(filepath.Dir(src), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(src, []byte("bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p := restoreInto(t, from)
	if len(p.made) != 1 || p.made[0] != "a.txt" || len(p.taken) != 1 || len(p.lost) != 0 {
		t.Fatalf("the restore made %v, gave content %+v and put %v in Lost and Found; want a.txt made alone",
			p.made, p.taken, p.lost)
	}
}
