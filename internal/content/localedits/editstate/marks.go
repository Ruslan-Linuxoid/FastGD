package editstate

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func MarkClean(w writer, ino stored.Ino, r stored.Remote, m stored.Sent, size int64) error {
	return w.InTx("mark clean", func(tx database.Tx) error {
		if err := tx.Uploaded(ino, r, m, size); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM pieces WHERE ino = ?`, ino); err != nil {
			return err
		}
		if size == 0 {
			return nil
		}

		_, err := tx.Exec(`INSERT INTO pieces(ino, off, len) VALUES (?, 0, ?)`, ino, size)
		return err
	})
}

func ClearUploadSession(w writer, ino stored.Ino) error {
	return update(w, "clear upload session", `DELETE FROM upload_sessions WHERE ino = ?`, ino)
}
