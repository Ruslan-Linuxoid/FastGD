package upload

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (r Rows) setUploadSession(ino stored.Ino, ses stored.Session) error {
	return r.write("set upload session", `INSERT INTO upload_sessions(ino, address, name, parent, mtime)
		SELECT ?1, ?2, ?3, ?4, ?5 WHERE EXISTS (SELECT 1 FROM items WHERE ino = ?1 AND dirty = 1)
		ON CONFLICT(ino) DO UPDATE SET address = excluded.address, name = excluded.name,
		parent = excluded.parent, mtime = excluded.mtime`,
		ino, ses.Address, ses.Name, ses.Parent, stamps.Nanos(ses.Mtime))
}

func (r Rows) clearUploadSession(ino stored.Ino) error {
	return r.write("clear upload session", `DELETE FROM upload_sessions WHERE ino = ?`, ino)
}

func (r Rows) markMetaSent(ino stored.Ino, rm stored.Remote, m stored.Sent) error {
	return r.s.InTx("mark metadata sent", func(tx database.Tx) error { return tx.MetaSent(ino, rm, m) })
}

func (r Rows) markCreateTried(ino stored.Ino) error {
	return r.write("mark create tried", `UPDATE items SET create_tried = 1 WHERE ino = ?`, ino)
}

func (r Rows) clearCreateTried(ino stored.Ino) error {
	return r.write("clear create tried", `UPDATE items SET create_tried = 0 WHERE ino = ?`, ino)
}
