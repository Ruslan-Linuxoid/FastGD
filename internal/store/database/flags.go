package database

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const changeReset = `dirty = 0, base = 0, base_tail = 0, reseal_only = 0`

func (tx txn) MetaChanged(ino stored.Ino) error {
	_, err := tx.Exec(`UPDATE items SET meta_dirty = 1 WHERE ino = ?`, ino)
	return err
}

func (tx txn) ContentChanged(ino stored.Ino, base int64, tail, reseal bool, due time.Time) error {
	_, err := tx.Exec(`UPDATE items SET dirty = 1, base = ?, base_tail = ?, reseal_only = ?, upload_after = ?
		WHERE ino = ?`, base, tail, reseal, stamps.Nanos(due), ino)
	return err
}

func (tx txn) OwnersChange(ino stored.Ino) error {
	_, err := tx.Exec(`UPDATE items SET reseal_only = 0 WHERE ino = ?`, ino)
	return err
}

func (tx txn) SetBase(ino stored.Ino, base int64, tail bool) error {
	_, err := tx.Exec(`UPDATE items SET base = ?, base_tail = ? WHERE ino = ?`, base, tail, ino)
	return err
}

func (tx txn) UploadAfter(ino stored.Ino, due time.Time) error {
	_, err := tx.Exec(`UPDATE items SET upload_after = ? WHERE ino = ?`, stamps.Nanos(due), ino)
	return err
}

func (tx txn) UploadsDueAt(at, past time.Time) error {
	_, err := tx.Exec(`UPDATE items SET upload_after = ? WHERE upload_after > ? AND ino IN (SELECT ino FROM ops)`,
		stamps.Nanos(at), stamps.Nanos(past))
	return err
}

func (tx txn) SettleMeta(ino stored.Ino) error {
	_, err := tx.Exec(`UPDATE items SET meta_dirty = 0 WHERE ino = ? AND meta_dirty = 1 AND r_exists = 1
		AND name = r_name AND parent = r_parent AND trashed = r_trashed AND mtime = r_mtime`, ino)
	return err
}

func (tx txn) MetaSent(ino stored.Ino, r stored.Remote, m stored.Sent) error {
	args := append([]any{sql.Named("version", r.Version), sql.Named("ino", ino)}, sentArgs(m)...)
	_, err := tx.Exec(`UPDATE items SET version = CASE WHEN dirty = 0 THEN :version ELSE version END,
		r_version = :version, dirty = CASE WHEN :sent_trashed THEN 0 ELSE dirty END, `+sentSet+` WHERE ino = :ino`,
		args...)
	return err
}

func (tx txn) Uploaded(ino stored.Ino, r stored.Remote, m stored.Sent, size int64) error {
	args := append(append(remoteArgs(r), sql.Named("ino", ino), sql.Named("size", size),
		sql.Named("seal_size", r.SealSize), sql.Named("open_md5", r.OpenMD5)), sentArgs(m)...)
	_, err := tx.Exec(`UPDATE items SET `+changeReset+`, r_exists = 1, size = :size, md5 = :md5, rev = :rev,
		version = :version, r_md5 = :md5, r_version = :version, mime = :mime, seal_size = :seal_size,
		open_md5 = :open_md5, `+sentSet+` WHERE ino = :ino`, args...)
	return err
}

func (tx txn) TakeDrivesState(ino stored.Ino) error {
	_, err := tx.Exec(`UPDATE items SET `+changeReset+`, meta_dirty = 0 WHERE ino = ?`, ino)
	return err
}

func (tx txn) TakeDrivesName(it stored.Item, name, parent string) error {
	it.Name = name
	_, err := tx.Exec(`UPDATE items SET name = ?, parent = ?, dname = ?, r_name = ?, r_parent = ?,
		meta_dirty = (trashed != r_trashed OR mtime != r_mtime) WHERE ino = ?`,
		name, parent, it.GroupName(), name, parent, it.Ino)
	return err
}

func (tx txn) RevertMeta(it stored.Item) error {
	it.Name = it.RName
	_, err := tx.Exec(`UPDATE items SET name = r_name, parent = r_parent, dname = ?, trashed = r_trashed,
		mtime = CASE WHEN dirty = 1 THEN mtime ELSE r_mtime END, meta_dirty = 0 WHERE ino = ?`, it.GroupName(), it.Ino)
	return err
}

func (tx txn) Shelve(it stored.Item, id, parent, name string) error {
	var zero stored.Item
	set := []string{`id = ?`, `lost = 1`, `parent = ?`, `name = ?`, `dname = ?`, `trashed = 0`, `dirty = 1`,
		`meta_dirty = 0`, `base = 0`, `base_tail = 0`, `upload_after = 0`, `reseal_only = 0`}
	moved := stored.Item{Name: name, Mime: it.Mime}
	args := []any{id, parent, name, moved.GroupName()}
	for _, c := range itemColumns {
		if c.drive && c.name != "mime" {
			set = append(set, c.name+` = ?`)
			args = append(args, c.at(&zero))
		}
	}
	_, err := tx.Exec(`UPDATE items SET `+strings.Join(set, ", ")+` WHERE ino = ?`, append(args, it.Ino)...)
	return err
}

func (tx txn) Unshelve(inos ...stored.Ino) error {
	set, err := json.Marshal(inos)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE items SET lost = 0 WHERE ino IN (SELECT value FROM json_each(?))`, string(set))
	return err
}
