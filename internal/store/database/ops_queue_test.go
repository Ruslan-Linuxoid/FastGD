package database

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestOperationsNeverWaitInALoop(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	a := made(t, s, drivekinds.KindDir, "root", "a")
	b := made(t, s, drivekinds.KindDir, a.ID, "b")
	opA, opB := opsOf(t, s, a.Ino)[0], opsOf(t, s, b.Ino)[0]
	tx, err := s.w.Begin()
	if err != nil {
		t.Fatal(err)
	}

	if err := need(tx, opA.ID, opB.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var free []int64
	rows, err := s.r.Query(`SELECT o.id FROM ops o
		WHERE NOT EXISTS (SELECT 1 FROM op_deps d JOIN ops n ON n.id = d.needs WHERE d.op = o.id)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		free = append(free, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(free) != 1 || free[0] != opA.ID {
		t.Fatalf("the operations that wait for none are %v, want that of the outer folder", free)
	}
}

func TestEveryChangeOfAnItemGetsItsOperation(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	it := inDrive(t, s, "f1", "a.txt")
	other := inDrive(t, s, "f2", "other.txt")
	err := inTx(s, "a change that knows nothing of operations", func(tx txn) error {
		_, err := tx.Exec(`UPDATE items SET name = 'b.txt', meta_dirty = 1 WHERE ino = ?`, it.Ino)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if ops := opsOf(t, s, it.Ino); len(ops) != 1 {
		t.Fatalf("the renamed item has the operations %+v, want one", ops)
	}

	renamed := file("f2", "root", "renamed.txt")
	mustPut(t, s, renamed)
	if ops := opsOf(t, s, other.Ino); len(ops) != 0 {
		t.Fatalf("an item that follows Drive has the operations %+v", ops)
	}
	var noted int
	if err := s.r.QueryRow(`SELECT count(*) FROM touched`).Scan(&noted); err != nil || noted != 0 {
		t.Fatalf("%d items are left noted as changed: %v", noted, err)
	}

	if _, err := s.w.Exec(`UPDATE items SET name = 'a.txt', meta_dirty = 1 WHERE ino = ?`, it.Ino); err != nil {
		t.Fatal(err)
	}
	if err := inTx(s, "another change", func(txn) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if ops := opsOf(t, s, it.Ino); len(ops) != 0 {
		t.Fatalf("the item put back as Drive holds it has the operations %+v", ops)
	}
}

func markDirty(s *Store, ino stored.Ino) error {
	return s.InTx("mark dirty", func(tx Tx) error {
		_, err := tx.Exec(`UPDATE items SET dirty = 1, base = 0, base_tail = 0 WHERE ino = ?`, ino)
		return err
	})
}
