package upload_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (s *stand) setSize(ino stored.Ino, size string) {
	s.t.Helper()
	if err := s.store.InTx("spoil a row", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET size = `+size+` WHERE ino = ?`, ino)
		return err
	}); err != nil {
		s.t.Fatal(err)
	}
}

func TestTheOperationOfARowThatCannotBeReadWaits(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		ino := s.writeFile("", "a.txt", []byte("text")).Ino
		s.setSize(ino, "'not a number'")
		s.later()
		ops, err := s.Rows().Ops(ino)
		if err != nil || len(ops) == 0 || len(s.logs("read the item of an operation")) == 0 {
			t.Fatalf("the operation of a row that cannot be read: left %v, %v, logged %v", ops, err,
				s.logs("read the item"))
		}
		if finished := s.logs("finish an operation"); len(finished) != 0 {
			t.Fatalf("the operation of a row that cannot be read was finished: %v", finished)
		}

		s.setSize(ino, "4")
		s.restart()
		s.uploadAll()
		if got := s.inDrive("a.txt"); string(got.Content) != "text" {
			t.Fatalf("Drive holds %q, want the file once its row reads", got.Content)
		}
	})
}
