package localedits

import (
	"context"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (m *Recorder) LinkID(it stored.Item, id string, rebind func() error) error {
	st := m.keeper.Lock(it)
	defer st.Unlock()
	if err := m.opt.Local.LinkLocal(it.Ino, it.ID, id); err != nil {
		return err
	}
	err := rebind()
	if err != nil {
		if uerr := m.opt.Local.UnlinkLocal(it.Ino, id); uerr != nil {
			m.opt.Log.Warn("drop the second name of a file's content", "id", it.ID, "err", uerr)
		}
	}
	return err
}

func (m *Recorder) Shelve(ctx context.Context, it stored.Item, fetch bool,
	move func(it stored.Item, rows func(record func() error) error) (stored.Item, error),
) (bool, error) {
	if fetch && it.Base > 0 {
		if err := m.basis.fetchAll(ctx, it.Ino); err != nil {
			return false, err
		}
	}
	st := m.keeper.Lock(it)
	defer st.Unlock()
	it, err := m.opt.Store.ByIno(it.Ino)
	if err != nil || !it.ContentLocal() || it.LocalOnly() {
		return false, err
	}
	lost, err := move(it, func(record func() error) error { return m.work.DropBaseIn(it.Ino, record) })
	if err != nil {
		return false, err
	}
	m.moved(st, lost)
	return true, nil
}

func (m *Recorder) TakeRemote(it stored.Item, take func() error) error {
	if !it.ContentLocal() {
		return take()
	}
	st := m.keeper.Lock(it)
	defer st.Unlock()
	if err := take(); err != nil {
		return err
	}
	err := m.opt.Disk.Remove(it.Ino, it.ID)
	m.gaveWay(it.Ino, st)
	return err
}
