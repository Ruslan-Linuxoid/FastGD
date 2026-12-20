package database

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (s *Store) ResetItems() error {
	return inTx(s, "reset", func(tx txn) error {
		_, err := tx.Exec(
			`DELETE FROM pieces; DELETE FROM upload_sessions; DELETE FROM op_deps; DELETE FROM ops; DELETE FROM items`)
		return err
	})
}

const upsertItem = `
	INSERT INTO items(id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, ctime,
		r_md5, r_version, r_name, r_parent, r_trashed, r_mtime, target, denied, rev, shared, seal_size, open_md5,
		not_mine, sealed_folder)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		kind = excluded.kind, mime = excluded.mime, ctime = excluded.ctime, target = excluded.target,
		denied = excluded.denied, shared = excluded.shared, not_mine = excluded.not_mine,
		sealed_folder = excluded.sealed_folder,
		size = CASE WHEN ` + sqlContentLocal + ` THEN size ELSE excluded.size END,
		md5 = CASE WHEN ` + sqlContentLocal + ` THEN md5 ELSE excluded.md5 END,
		rev = CASE WHEN ` + sqlContentLocal + ` THEN rev ELSE excluded.rev END,
		seal_size = CASE WHEN ` + sqlContentLocal + ` THEN seal_size ELSE excluded.seal_size END,
		open_md5 = CASE WHEN ` + sqlContentLocal + ` OR excluded.md5 = md5 THEN open_md5 ELSE excluded.open_md5 END,
		version = CASE WHEN ` + sqlContentLocal + ` THEN version ELSE excluded.version END,
		name = CASE WHEN meta_dirty = 1 THEN name ELSE excluded.name END,
		parent = CASE WHEN meta_dirty = 1 THEN parent ELSE excluded.parent END,
		dname = CASE WHEN meta_dirty = 1 THEN dname ELSE excluded.dname END,
		trashed = CASE WHEN meta_dirty = 1 THEN trashed ELSE excluded.trashed END,
		mtime = CASE WHEN meta_dirty = 1 OR dirty = 1 THEN mtime ELSE excluded.mtime END,
		r_md5 = excluded.r_md5, r_version = excluded.r_version,
		r_name = excluded.r_name, r_parent = excluded.r_parent,
		r_trashed = excluded.r_trashed, r_mtime = excluded.r_mtime`

func upsertArgs(it stored.Item) []any {
	return []any{it.ID, it.Kind, it.Mime, it.Name, it.Parent, it.GroupName(),
		it.Trashed, it.Size, it.MD5, it.Version, stamps.Nanos(it.Mtime), stamps.Nanos(it.Ctime),
		it.MD5, it.Version, it.Name, it.Parent, it.Trashed, stamps.Nanos(it.Mtime), it.ShortcutTarget, it.Denied, it.Rev,
		it.Shared, it.SealSize, it.OpenMD5, it.NotMine, it.SealedFolder}
}

func (s *Store) PutItems(items []stored.Item) error {
	tx, err := s.w.Begin()
	if err != nil {
		return fmt.Errorf("put: %w", err)
	}
	defer tx.Rollback()
	st, err := tx.Prepare(upsertItem)
	if err != nil {
		return fmt.Errorf("put: %w", err)
	}
	defer st.Close()
	for _, it := range items {
		if _, err := st.Exec(upsertArgs(it)...); err != nil {
			return fmt.Errorf("put %s: %w", it.ID, err)
		}
	}
	if err := commit(tx); err != nil {
		return fmt.Errorf("put: %w", err)
	}
	return nil
}

func (s Visible) ApplyChanges(changes []stored.Change, token string, rule stored.ChangeRule) ([]stored.Applied, error) {
	out, err := s.applyChanges(changes, token, rule)
	if err != nil {
		return nil, fmt.Errorf("apply changes: %w", err)
	}
	return out, nil
}

func (s Visible) applyChanges(changes []stored.Change, token string, rule stored.ChangeRule) ([]stored.Applied, error) {
	tx, err := s.w.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	out := make([]stored.Applied, 0, len(changes))
	for _, ch := range changes {
		before, err := itemOrNil(tx, ch.ID)
		if err != nil {
			return nil, err
		}
		after, err := applyOne(tx, ch, before, rule)
		if err != nil {
			return nil, err
		}
		out = append(out, stored.Applied{Before: before, After: after})
	}
	if err := putState(tx, statekeys.ChangesToken, token); err != nil {
		return nil, err
	}
	if err := commit(tx); err != nil {
		return nil, err
	}
	return out, nil
}

func itemOrNil(q db, id string) (*stored.Item, error) {
	it, err := itemByID(q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func applyOne(tx txn, ch stored.Change, before *stored.Item, rule stored.ChangeRule) (*stored.Item, error) {
	keep, err := rule.Keeps(ch, before)
	if err != nil {
		return nil, err
	}
	if keep {
		return before, nil
	}
	if ch.Removed {
		if before == nil {
			return nil, nil
		}
		return nil, deleteItem(tx, before.Ino)
	}

	if _, err := tx.Exec(upsertItem, upsertArgs(ch.Item)...); err != nil {
		return nil, fmt.Errorf("change of %s: %w", ch.ID, err)
	}
	return itemOrNil(tx, ch.ID)
}

func deleteItem(tx txn, ino stored.Ino) error {
	if _, err := tx.Exec(`DELETE FROM pieces WHERE ino = ?`, ino); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM items WHERE ino = ?`, ino); err != nil {
		return err
	}
	return dropOps(tx, ino)
}

var itemCols = columnNames(false)

type scanner interface{ Scan(dest ...any) error }

func scanItem(sc scanner) (stored.Item, string, error) {
	var it stored.Item
	var dname string
	into := make([]any, len(itemColumns))
	for i, c := range itemColumns {
		switch {
		case c.name == "dname":
			into[i] = &dname
			continue
		case c.at == nil:
			into[i] = new(any)
			continue
		}
		into[i] = c.at(&it)
	}
	err := sc.Scan(into...)
	return it, dname, err
}

func itemByID(q db, id string) (stored.Item, error) {
	it, _, err := scanItem(q.QueryRow(`SELECT `+itemCols+` FROM items WHERE id = ?`, id))
	return it, err
}

func queryItem(s *Store, query string, args ...any) (stored.Item, error) {
	it, _, err := scanItem(s.r.QueryRow(query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return stored.Item{}, ErrNotFound
	}
	if err != nil {
		return stored.Item{}, err
	}
	if err := s.hook(stepRead, it); err != nil {
		return stored.Item{}, err
	}
	return it, nil
}

func (s *Store) Knows(id string) (bool, error) {
	return scalar[bool](s.r, "item "+id, `SELECT EXISTS (SELECT 1 FROM items WHERE id = ?)`, id)
}

func (s *Store) ByIno(ino stored.Ino) (stored.Item, error) {
	if it, ok := s.Listed.Item(ino); ok {
		if err := s.hook(stepRead, it); err != nil {
			return stored.Item{}, err
		}
		return it, nil
	}
	at, keeps := s.Listed.Now()
	it, err := queryItem(s, `SELECT `+itemCols+` FROM items WHERE ino = ?`, ino)
	if err == nil && keeps {
		s.Listed.KeepOne(at, it)
	}
	return it, err
}

func (s *Store) ByID(id string) (stored.Item, error) {
	return queryItem(s, `SELECT `+itemCols+` FROM items WHERE id = ?`, id)
}
