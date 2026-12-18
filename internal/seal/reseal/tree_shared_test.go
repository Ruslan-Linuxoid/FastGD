package reseal

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAWalkReachesTheFilesBelowItsFolderAloneBesideSharedWithMe(t *testing.T) {
	t.Parallel()
	s, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.SetState(statekeys.RootID, "root"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTop("root", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	dir := func(id, parent, name string) stored.Item {
		return stored.Item{ID: id, Kind: drivekinds.KindDir, Mime: drivekinds.MimeFolder, Name: name, Parent: parent}
	}
	file := func(id, parent, name string, shared bool) stored.Item {
		return stored.Item{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: name, Parent: parent,
			Shared: shared}
	}
	project := dir("p", drivekinds.SharedWithMeID, "Project")
	project.Shared = true
	vault := dir("v", "root", "Vault")
	err = s.PutItems([]stored.Item{project, file("plan", "p", "plan.txt", true), vault,
		dir("sub", "v", "Sub"), file("a", "v", "a.txt", true), file("b", "sub", "b.txt", false)})
	if err != nil {
		t.Fatal(err)
	}
	vault, err = s.ByID("v")
	if err != nil {
		t.Fatal(err)
	}
	var reached []string
	n := Walk(s, vault, func(it stored.Item) int {
		reached = append(reached, it.ID)
		return 1
	}, func(id string, err error) int {
		t.Fatalf("the folder %s could not be read: %v", id, err)
		return 0
	})
	slices.Sort(reached)
	if n != 2 || !slices.Equal(reached, []string{"a", "b"}) {
		t.Fatalf("the walk of Vault counted %d and reached %v, want a and b", n, reached)
	}
}
