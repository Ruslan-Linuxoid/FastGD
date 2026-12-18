package database

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func made(t *testing.T, s *Store, kind drivekinds.Kind, parent, name string) stored.Item {
	t.Helper()
	mime := "text/plain"
	if kind == drivekinds.KindDir {
		mime = drivekinds.MimeFolder
	}
	it, err := createHere(s, stored.Item{Kind: kind, Mime: mime, Name: name, Parent: parent})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

type queuedOp struct {
	ID    int64
	State stored.OpState
}

func opsOf(t *testing.T, s *Store, ino stored.Ino) []queuedOp {
	t.Helper()
	rows, err := s.r.Query(`SELECT id, state FROM ops WHERE ino = ? ORDER BY id`, ino)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []queuedOp
	for rows.Next() {
		var op queuedOp
		if err := rows.Scan(&op.ID, &op.State); err != nil {
			t.Fatal(err)
		}
		out = append(out, op)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func inDrive(t *testing.T, s *Store, id, name string) stored.Item {
	t.Helper()
	mustPut(t, s, file(id, "root", name))
	it, err := s.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestChangesOfOneItemGoIntoItsQueuedOperation(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	it := inDrive(t, s, "f1", "a.txt")
	if err := renameHere(s, it, "b.txt"); err != nil {
		t.Fatal(err)
	}
	first := requireOneQueuedOp(t, s, it, "a rename")
	if err := renameHere(s, it, "c.txt"); err != nil {
		t.Fatal(err)
	}
	if op, got := requireOneQueuedOp(t, s, it, "two renames"), itemNow(t, s, it); op.ID != first.ID || got.Dirty ||
		got.RName != "a.txt" || got.Name != "c.txt" {
		t.Fatalf("two renames left %+v of the item %+v", op, got)
	}
	requireRenameAndRemovalAreOneOperation(t, s, it, first)
}

func requireOneQueuedOp(t *testing.T, s *Store, it stored.Item, what string) queuedOp {
	t.Helper()
	ops := opsOf(t, s, it.Ino)
	if len(ops) != 1 || ops[0].State != stored.OpQueued {
		t.Fatalf("after %s the item has the operations %+v, want one in the queue", what, ops)
	}
	return ops[0]
}

func itemNow(t *testing.T, s *Store, it stored.Item) stored.Item {
	t.Helper()
	got, err := s.ByIno(it.Ino)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func requireRenameAndRemovalAreOneOperation(t *testing.T, s *Store, it stored.Item, first queuedOp) {
	t.Helper()

	if err := trashHere(s, it.Ino); err != nil {
		t.Fatal(err)
	}
	if op, got := requireOneQueuedOp(t, s, it, "a rename and a removal"), itemNow(t, s, it); op.ID != first.ID ||
		!got.Trashed || got.Name != "c.txt" {
		t.Fatalf("a rename and a removal left %+v of the item %+v", op, got)
	}
}

func TestChangeBackLeavesNoOperation(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	it := inDrive(t, s, "f1", "a.txt")
	if err := renameHere(s, it, "b.txt"); err != nil {
		t.Fatal(err)
	}
	if err := renameHere(s, it, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if ops := opsOf(t, s, it.Ino); len(ops) != 0 {
		t.Fatalf("a rename and one back left %+v", ops)
	}
	if now, _ := s.ByIno(it.Ino); now.MetaDirty {
		t.Fatal("the item put back as Drive holds it still counts as changed here")
	}
}

func TestCreationAbsorbsWhatFollowsAndATrashingUndoesIt(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	it := made(t, s, drivekinds.KindFile, "root", "new.txt")
	when := time.Unix(500, 0)
	if err := s.InTx("set mtime", func(tx Tx) error {
		_, err := tx.Exec(`UPDATE items SET mtime = ?, meta_dirty = 1 WHERE ino = ?`, stamps.Nanos(when), it.Ino)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := renameHere(s, it, "named.txt"); err != nil {
		t.Fatal(err)
	}
	ops := opsOf(t, s, it.Ino)
	got, err := s.ByIno(it.Ino)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || got.RExists || !got.Mtime.Equal(when) || got.Name != "named.txt" {
		t.Fatalf("a creation, a time and a rename left %+v of the item %+v", ops, got)
	}
	if err := trashHere(s, it.Ino); err != nil {
		t.Fatal(err)
	}
	if ops := opsOf(t, s, it.Ino); len(ops) != 0 {
		t.Fatalf("a creation and a trashing left %+v", ops)
	}
}
