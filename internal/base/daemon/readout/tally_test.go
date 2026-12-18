package readout

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestStatusCountsAChangedFileOfLostAndFoundAsLostAlone(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	file := func(id string) stored.Item {
		return stored.Item{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: id, Parent: "root", Size: 5}
	}
	if err := s.PutItems([]stored.Item{file("kept"), file("lost")}); err != nil {
		t.Fatal(err)
	}
	if err := s.InTx("changed here", func(tx database.Tx) error {
		if _, err := tx.Exec(`UPDATE items SET dirty = 1 WHERE id IN ('kept', 'lost')`); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE items SET lost = 1 WHERE id = 'lost'`)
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
	st, err := ReadStatus(ro, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st.DirtyFiles != 1 || st.DirtyBytes != 5 || st.LostFiles != 1 {
		t.Fatalf("status counts %d files of %d bytes waiting and %d in Lost and Found, want 1 of 5 and 1",
			st.DirtyFiles, st.DirtyBytes, st.LostFiles)
	}
}
