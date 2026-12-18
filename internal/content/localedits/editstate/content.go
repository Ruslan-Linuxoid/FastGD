package editstate

import (
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Store interface {
	writer

	ByIno(ino stored.Ino) (stored.Item, error)
}

type writer interface {
	InTx(what string, change func(tx database.Tx) error) error
}

func update(w writer, what, query string, args ...any) error {
	return w.InTx(what, func(tx database.Tx) error {
		_, err := tx.Exec(query, args...)
		return err
	})
}

func SetLocal(w writer, ino stored.Ino, size int64, mtime time.Time, gen int64, uploadAfter time.Time) error {
	return w.InTx("set local state", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET size = ?, mtime = ?, content_gen = ? WHERE ino = ?`,
			size, stamps.Nanos(mtime), gen, ino)
		if err != nil {
			return err
		}
		return tx.UploadAfter(ino, uploadAfter)
	})
}

func MarkDirty(w writer, ino stored.Ino, base int64, tail, reseal bool, due time.Time) error {
	return w.InTx("mark dirty", func(tx database.Tx) error {
		return tx.ContentChanged(ino, base, tail, reseal, due)
	})
}

func EndReseal(w writer, ino stored.Ino) error {
	return w.InTx("end a reseal alone", func(tx database.Tx) error { return tx.OwnersChange(ino) })
}

func SetRev(w writer, ino stored.Ino, rev string) error {
	return update(w, "set revision", `UPDATE items SET rev = ? WHERE ino = ?`, rev, ino)
}

func SaveMtime(w writer, ino stored.Ino, mtime time.Time) error {
	return w.InTx("set mtime", func(tx database.Tx) error {
		if _, err := tx.Exec(`UPDATE items SET mtime = ? WHERE ino = ?`, stamps.Nanos(mtime), ino); err != nil {
			return err
		}
		return tx.MetaChanged(ino)
	})
}
