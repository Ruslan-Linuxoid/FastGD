package localedits

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
)

func TestRecountCountsEachFileByItsItem(t *testing.T) {
	k := open(t)
	k.created(t, "id-a", "a.bin", make([]byte, 5000))
	b := k.created(t, "id-b", "b.bin", make([]byte, 300))
	c := k.created(t, "id-c", "c.bin", make([]byte, 20))
	if err := filetree.Trash(k.store.Visible(), b.Ino); err != nil {
		t.Fatal(err)
	}
	if err := k.store.InTx("forget c", func(tx database.Tx) error {
		_, err := tx.Exec(`DELETE FROM items WHERE ino = ?`, c.Ino)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := k.Keeper.Bytes(); got != 5320 {
		t.Fatalf("before the recount: %d bytes wait, want 5320", got)
	}
	k.Keeper.Recount()
	if got := k.Keeper.Bytes(); got != 5000 {
		t.Fatalf("after the recount: %d bytes wait, want 5000", got)
	}
}
