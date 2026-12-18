package recovery_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

func TestAFileOfTheCopyInSharedWithMeComesBackInItsFolder(t *testing.T) {
	t.Parallel()
	project := stored.Item{ID: "p", Kind: drivekinds.KindDir, Mime: drivekinds.MimeFolder, Name: "P",
		Parent: drivekinds.SharedWithMeID, Shared: true}
	it := stored.Item{ID: fileID, Kind: drivekinds.KindFile, Name: "a.txt", Parent: "p", MD5: "m1", Size: 5,
		Shared: true}
	from := t.TempDir()
	tree(t, recovery.DBPath(from), true, project, it)
	src := contentcache.PathIn(recovery.ContentDir(from), it.ID)
	if err := os.MkdirAll(filepath.Dir(src), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := stored.Item{ID: "m", Kind: drivekinds.KindDir, Mime: drivekinds.MimeFolder, Name: "Mine",
		Parent: "root"}
	namesake := stored.Item{ID: "n", Kind: drivekinds.KindFile, Name: "P", Parent: "m", Shared: true}
	p := restoreInto(t, from, project, it, mine, namesake)
	if len(p.made) != 0 || len(p.taken) != 1 || !p.taken[0].over || p.taken[0].it.ID != fileID || len(p.lost) != 0 {
		t.Fatalf("the restore made %v, gave content %+v and put %v in Lost and Found; want the content over the file",
			p.made, p.taken, p.lost)
	}
}
