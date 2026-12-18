package filetree

import (
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func piecesOf(t *testing.T, tree Tree, ino stored.Ino) int {
	t.Helper()
	var n int
	if err := tree.s.Read().QueryRow(`SELECT count(*) FROM pieces WHERE ino = ?`, ino).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func forget(t *testing.T, tree Tree, id string) (stored.Item, string, bool) {
	t.Helper()
	it, err := tree.s.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	var parent string
	var gone bool
	if err := Change(tree.s.Visible(), "forget", func(o Ops) error {
		parent, gone, err = o.Forget(it.Ino)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return it, parent, gone
}

func TestForgetTakesOnlyAnItemDriveNeverHad(t *testing.T) {
	t.Parallel()
	tree := openTest(t)
	setRoot(t, tree)
	mustPut(t, tree, dir("d", "root", "D"), file("here", "d", "here.txt"), file("drive", "d", "drive.txt"))
	exec(t, tree, `UPDATE items SET r_exists = 0 WHERE id = 'here'`,
		`INSERT INTO pieces(ino, off, len) SELECT ino, 0, 10 FROM items WHERE id IN ('here', 'drive')`)
	it, parent, gone := forget(t, tree, "here")
	if !gone || parent != "d" || piecesOf(t, tree, it.Ino) != 0 {
		t.Fatalf("Forget of an item made here: gone %v, parent %q, %d pieces", gone, parent, piecesOf(t, tree, it.Ino))
	}
	if _, err := tree.s.ByIno(it.Ino); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("the item made here is still there: %v", err)
	}
	it, parent, gone = forget(t, tree, "drive")
	if gone || parent != "" || piecesOf(t, tree, it.Ino) != 1 {
		t.Fatalf("Forget of an item of Drive: gone %v, parent %q, %d pieces", gone, parent, piecesOf(t, tree, it.Ino))
	}
	if _, err := tree.s.ByIno(it.Ino); err != nil {
		t.Fatalf("the item of Drive is gone: %v", err)
	}
}
