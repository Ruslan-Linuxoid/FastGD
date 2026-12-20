package filetree

import (
	"database/sql"
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Ops struct {
	v  database.Visible
	tx database.Tx
}

func Change(v database.Visible, what string, do func(o Ops) error) error {
	return v.InTx(what, func(tx database.Tx) error { return do(Ops{v, tx}) })
}

type Folder func(o Ops) (string, error)

func Key(id string) Folder { return func(Ops) (string, error) { return id, nil } }

func (o Ops) Tx() database.Tx { return o.tx }

func (o Ops) Went(g stored.Gone) { o.v.Went(g) }

func Create(v database.Visible, it stored.Item) (stored.Item, error) {
	var made stored.Item
	err := Change(v, "create", func(o Ops) (err error) {
		made, err = o.Create(it)
		return err
	})
	return made, err
}

func (o Ops) Create(it stored.Item) (stored.Item, error) {
	id, err := drivekinds.NewLocalKey()
	if err != nil {
		return stored.Item{}, err
	}
	it.ID = id
	it.RExists = false
	it.Dirty = it.Kind == drivekinds.KindFile
	_, err = o.tx.Exec(`INSERT INTO items(id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, `+
		`ctime, r_exists, dirty, upload_after, service)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, '', 0, ?, ?, 0, ?, ?, ?)`,
		it.ID, it.Kind, it.Mime, it.Name, it.Parent, it.GroupName(), it.Size,
		stamps.Nanos(it.Mtime), stamps.Nanos(it.Ctime), it.Dirty, stamps.Nanos(it.UploadAfter), it.Service)
	if err != nil {
		return stored.Item{}, err
	}
	return o.tx.Item(it.ID)
}

func (o Ops) Rename(it stored.Item, parent, name string, service *bool) error {
	it.Name = name
	_, err := o.tx.Exec(`UPDATE items SET parent = ?, name = ?, dname = ? WHERE ino = ?`,
		parent, name, it.GroupName(), it.Ino)
	if err == nil {
		err = o.tx.MetaChanged(it.Ino)
	}
	if err != nil || service == nil {
		return err
	}
	return o.tx.SetService(it.ID, *service)
}

func Trash(v database.Visible, ino stored.Ino) error {
	return Change(v, "trash", func(o Ops) error { return o.Trash(ino) })
}

func (o Ops) Trash(ino stored.Ino) error {
	if _, err := o.tx.Exec(`UPDATE items SET trashed = 1 WHERE ino = ?`, ino); err != nil {
		return err
	}
	return o.tx.MetaChanged(ino)
}

func (o Ops) Forget(ino stored.Ino) (string, bool, error) {
	var parent string
	err := o.tx.QueryRow(`DELETE FROM items WHERE ino = ? AND r_exists = 0 RETURNING parent`, ino).Scan(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	_, err = o.tx.Exec(`DELETE FROM pieces WHERE ino = ?`, ino)
	return parent, err == nil, err
}

func (o Ops) ForgetEmpty(ino stored.Ino) (bool, error) {
	res, err := o.tx.Exec(`DELETE FROM items WHERE ino = ? AND kind = CAST(? AS INTEGER) AND r_exists = 0
		AND NOT EXISTS (SELECT 1 FROM items c WHERE c.parent = items.id)`, ino, drivekinds.KindDir)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (o Ops) Replace(it stored.Item, target stored.Ino, parent, name string, service *bool) error {
	if err := o.tx.MarkReplaced(target, it.Ino); err != nil {
		return err
	}
	if err := o.Trash(target); err != nil {
		return err
	}
	return o.Rename(it, parent, name, service)
}

func (o Ops) Swap(it, target stored.Item, parent, name string) error {
	return o.tx.Swap(it, target, parent, name)
}

func (o Ops) SetDenied(denied map[string]drivekinds.Denied) ([]stored.Ino, error) {
	var changed []stored.Ino
	for id, d := range denied {
		var ino stored.Ino
		err := o.tx.QueryRow(`UPDATE items SET denied = ?1 WHERE id = ?2 AND denied != ?1 RETURNING ino`, d, id).
			Scan(&ino)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		changed = append(changed, ino)
	}
	return changed, nil
}
