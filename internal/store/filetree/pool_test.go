package filetree

import (
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestPoolGivesNoFileIDThatIsTaken(t *testing.T) {
	t.Parallel()
	tree := openTest(t)
	setRoot(t, tree)
	if err := tree.AddIDs([]string{"id1", "id2", "id3", "id4"}); err != nil {
		t.Fatal(err)
	}
	at := func(id, name string) stored.Item {
		it := file(id, "root", name)
		it.RName, it.RParent = name, "root"
		return it
	}
	mustPut(t, tree, at("id1", "a"), at("id3", "b"))
	if err := tree.DropIDs(func(id string) bool { return id == "id2" }); err != nil {
		t.Fatal(err)
	}
	if id, err := tree.TakeID(); err != nil || id != "id4" {
		t.Fatalf("the pool gave %q: %v, want id4, the only fileId not taken", id, err)
	}
	if _, err := tree.TakeID(); !errors.Is(err, ErrNoIDs) {
		t.Fatalf("the pool with nothing left gave %v", err)
	}
}
