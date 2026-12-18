package database

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func createHere(s *Store, it stored.Item) (stored.Item, error) {
	var made stored.Item
	err := s.InTx("create", func(tx Tx) error {
		id, err := drivekinds.NewLocalKey()
		if err != nil {
			return err
		}
		it.ID = id
		_, err = tx.Exec(`INSERT INTO items(id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, `+
			`ctime, r_exists, dirty, upload_after, service)
			VALUES (?, ?, ?, ?, ?, ?, 0, ?, '', 0, ?, ?, 0, ?, ?, ?)`,
			it.ID, it.Kind, it.Mime, it.Name, it.Parent, it.GroupName(), it.Size,
			stamps.Nanos(it.Mtime), stamps.Nanos(it.Ctime), it.Kind == drivekinds.KindFile, stamps.Nanos(it.UploadAfter),
			it.Service)
		if err != nil {
			return err
		}
		made, err = itemByID(tx, it.ID)
		return err
	})
	return made, err
}

func renameHere(s *Store, it stored.Item, name string) error {
	it.Name = name
	return s.InTx("rename", func(tx Tx) error {
		_, err := tx.Exec(`UPDATE items SET parent = 'root', name = ?, dname = ?, meta_dirty = 1 WHERE ino = ?`,
			name, it.GroupName(), it.Ino)
		return err
	})
}

func trashHere(s *Store, ino stored.Ino) error {
	return s.InTx("trash", func(tx Tx) error {
		_, err := tx.Exec(`UPDATE items SET trashed = 1, meta_dirty = 1 WHERE ino = ?`, ino)
		return err
	})
}
