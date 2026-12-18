package database

import (
	"errors"
	"strconv"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func nameShown(tx txn) error {
	all, links, err := unnamedItems(tx)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return nil
	}
	n := &namer{tx: tx, p: pathsOver(tx)}
	root, err := n.p.rootID()
	if err != nil {
		return err
	}
	if all, err = n.shownOnly(all, links, root); err != nil {
		return err
	}
	if err := n.givePlain(all); err != nil {
		return err
	}
	return n.giveNumbered()
}

func nameAll(s *Store) error {
	tx, err := s.w.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := nameShown(tx); err != nil {
		return err
	}
	return tx.Commit()
}

const nameRules = 4

func renameGroups(s *Store) error {

	rules, err := statekeys.Value(s.w, statekeys.NameRules)
	if err != nil {
		return err
	}
	if rules == strconv.Itoa(nameRules) {
		return nil
	}
	stale, err := groupsStale(s)
	if err != nil {
		return err
	}

	tx, err := s.w.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, n := range stale {

		kind := n.it.Kind
		if kind == drivekinds.KindHidden {
			kind = drivekinds.KindOf(n.it.Mime)
		}
		if _, err := tx.Exec(`UPDATE items SET dname = ?, kind = ? WHERE ino = ?`, n.it.GroupName(), kind,
			n.it.Ino); err != nil {
			return err
		}
	}
	if err := putState(tx, statekeys.NameRules, strconv.Itoa(nameRules)); err != nil {
		return err
	}
	return tx.Commit()
}

type named struct {
	it    stored.Item
	dname string
}

func groupsStale(s *Store) ([]named, error) {
	rows, err := s.w.Query(`SELECT ` + itemCols + ` FROM items`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stale []named
	for rows.Next() {
		it, dname, err := scanItem(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		if dname != it.GroupName() || it.Kind == drivekinds.KindHidden {
			stale = append(stale, named{it, dname})
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return stale, nil
}
