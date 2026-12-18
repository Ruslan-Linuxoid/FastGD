package localedits

import (
	"errors"
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var ErrDenied = errors.New("the content of the file may not be changed")

func (m *Changes) markChanged(based, it stored.Item, st *editstate.State) (stored.Item, error) {
	if based.ContentLocal() || based.MD5 != it.MD5 || based.Size != it.Size {
		return it, errAnotherBase
	}
	it, err := m.makeDirty(it, st, false, nil, time.Time{})
	if err != nil {
		return it, fmt.Errorf("mark the file changed here: %w", err)
	}
	return it, nil
}

func (m *Changes) dropSession(it stored.Item, st *editstate.State) error {
	if !st.Session {
		return nil
	}
	if err := editstate.ClearUploadSession(m.opt.Store, it.Ino); err != nil {
		return fmt.Errorf("drop the upload session: %w", err)
	}
	st.Session = false
	return nil
}

func (m *Changes) readLocked(ino stored.Ino, st *editstate.State) (stored.Item, error) {
	it, err := m.opt.Store.ByIno(ino)
	if errors.Is(err, database.ErrNotFound) {

		m.keeper.Gone(st.Ino, st)
	}
	if err != nil {
		return it, err
	}

	st.Dirty = it.ContentLocal()
	if it.Denied.Has(drivekinds.DenyModify) {
		return it, ErrDenied
	}
	if !st.Dirty {
		st.Size = it.Size
	}
	return it, nil
}

func (m *Changes) reserveRoom(it stored.Item, st *editstate.State, newSize func(size int64) int64) error {
	if m.opt.Quota == nil {
		return nil
	}
	old := int64(0)
	if st.Dirty {
		old = st.Size
	}
	return m.opt.Quota.Room(it, old, newSize(st.Size), m.keeper.Bytes())
}
