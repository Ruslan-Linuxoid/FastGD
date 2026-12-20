package filesystem

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/sharedwithme"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type store struct {
	db     *database.Store
	shared *sharedwithme.List
}

func (s store) Children(parent string) ([]stored.Entry, error) {
	if parent == drivekinds.SharedWithMeID {
		return s.shared.Children(s.db)
	}
	return s.db.Children(parent)
}

func (s store) Lookup(parent, name string) (stored.Item, error) {
	if parent == drivekinds.SharedWithMeID {
		return s.shared.Lookup(s.db, name)
	}
	return s.db.Lookup(parent, name)
}

func (s store) Child(ino uint64, name string) (dir, it stored.Item, err error) {
	dir, it, ok, known := s.db.Listed.Under(stored.Ino(ino), name)
	if known && dir.ID != drivekinds.SharedWithMeID {
		if !ok {
			return dir, it, database.ErrNotFound
		}
		return dir, it, nil
	}
	r, err := database.ReadSnapshot(s.db, "lookup")
	if err != nil {
		return dir, it, err
	}
	defer r.Rollback()
	dir, it, err = r.Child(stored.Ino(ino), name)
	if dir.ID == drivekinds.SharedWithMeID {
		it, err = s.shared.Lookup(s.db, name)
	}
	return dir, it, err
}
