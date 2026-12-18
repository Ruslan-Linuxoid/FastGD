package workcopy

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func setBase(w Store, ino stored.Ino, base int64, tail bool) error {
	return w.InTx("set base", func(tx database.Tx) error { return tx.SetBase(ino, base, tail) })
}
