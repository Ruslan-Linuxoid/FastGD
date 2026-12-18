package database

import (
	"strings"
	"testing"
)

func TestOperationsThatDoNotSettleFailTheTransaction(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	it := inDrive(t, s, "f1", "a.txt")
	err := inTx(s, "a change whose settling goes round", func(tx txn) error {

		if _, err := tx.Exec(`CREATE TEMP TRIGGER round AFTER UPDATE OF meta_dirty ON items
			WHEN NEW.meta_dirty = 0 BEGIN UPDATE items SET meta_dirty = 1 WHERE ino = NEW.ino; END`); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE items SET meta_dirty = 1 WHERE ino = ?`, it.Ino)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "do not settle") {
		t.Fatalf("a transaction whose operations go round ends with %v", err)
	}
	var left int
	if err := s.r.QueryRow(`SELECT count(*) FROM touched`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d items stay noted after the failed transaction: %v", left, err)
	}
}
