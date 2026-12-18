package database

import (
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (s *Store) SetTop(rootID string, mtime time.Time) error {
	return inTx(s, "set the root of the mount", func(tx txn) error { return setTop(tx, rootID, stamps.Nanos(mtime)) })
}

func setTop(tx txn, rootID string, at int64) error {
	if _, err := tx.Exec(`
		INSERT INTO items(ino, id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, ctime, service)
		VALUES (?, ?, ?, ?, '', '', '', 0, 0, '', 0, ?, 0, 1)
		ON CONFLICT(id) DO UPDATE SET mtime = excluded.mtime`,
		stored.RootIno, drivekinds.TopID, drivekinds.KindDir, drivekinds.MimeFolder, at); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO items(id, kind, mime, name, parent, dname, shown_as, trashed, size, md5, version, mtime, ctime,
			r_name, r_parent)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, '', 0, ?, 0, ?, ?)
		ON CONFLICT(id) DO UPDATE SET mtime = excluded.mtime, name = excluded.name, parent = excluded.parent,
			dname = excluded.dname, shown_as = excluded.shown_as, r_name = excluded.r_name,
			r_parent = excluded.r_parent`,
		rootID, drivekinds.KindDir, drivekinds.MimeFolder, drivekinds.MyDriveName, drivekinds.TopID,
		drivekinds.MyDriveName, drivekinds.MyDriveName, at, drivekinds.MyDriveName, drivekinds.TopID); err != nil {
		return err
	}
	folders := []struct{ id, name string }{{drivekinds.SharedWithMeID, drivekinds.SharedWithMeName},
		{drivekinds.SharedDrivesID, drivekinds.SharedDrivesName}}
	for _, f := range folders {
		if _, err := tx.Exec(`
			INSERT INTO items(id, kind, mime, name, parent, dname, shown_as, trashed, size, md5, version, mtime,
				ctime, service)
			VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, '', 0, ?, 0, 1)
			ON CONFLICT(id) DO UPDATE SET mtime = excluded.mtime`,
			f.id, drivekinds.KindDir, drivekinds.MimeFolder, f.name, drivekinds.TopID, f.name, f.name, at); err != nil {
			return err
		}
	}
	return nil
}
