package filetree

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestUnuploadedLeavesOutLostAndFound(t *testing.T) {
	t.Parallel()
	tree := openTest(t)
	setRoot(t, tree)
	mustPut(t, tree, file("kept", "root", "a.txt"), file("lost", "root", "b.txt"))
	if err := tree.s.InTx("changed here", func(tx database.Tx) error {
		if _, err := tx.Exec(`UPDATE items SET dirty = 1 WHERE id IN ('kept', 'lost')`); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE items SET lost = 1 WHERE id = 'lost'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	items, err := tree.Unuploaded()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "kept" {
		t.Fatalf("Unuploaded lists %v, want the file of Drive alone", items)
	}
}
