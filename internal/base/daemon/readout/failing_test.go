package readout

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func failingStatus(t *testing.T, change string) (Status, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	file := func(id string) stored.Item {
		return stored.Item{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: id, Parent: "root", Size: 5}
	}
	if err := s.PutItems([]stored.Item{file("kept"), file("other")}); err != nil {
		t.Fatal(err)
	}
	if err := s.InTx("failed operations", func(tx database.Tx) error {
		if _, err := tx.Exec(`INSERT INTO ops(ino, state, attempts) SELECT ino, 0, 1 FROM items`); err != nil {
			return err
		}
		_, err := tx.Exec(change)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	ro, err := database.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	return ReadStatus(ro, time.Now().Add(-24*time.Hour))
}

func TestStatusLeavesOutAGoneItemAndFailsOnAnUnreadOne(t *testing.T) {
	t.Parallel()
	st, err := failingStatus(t, `DELETE FROM items WHERE id = 'other'`)
	if err != nil || len(st.Failing) != 1 {
		t.Fatalf("status with an item gone: %+v, %v; want kept alone", st.Failing, err)
	}
	if st, err := failingStatus(t, `UPDATE items SET size = 'not a number' WHERE id = 'other'`); err == nil {
		t.Fatalf("status with an item that cannot be read: %+v, want an error", st.Failing)
	}
}
