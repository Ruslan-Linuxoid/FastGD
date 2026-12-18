package localedits

import (
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var ErrMD5 = errors.New("md5 in Drive differs from the bytes sent")

type outcome int

const (
	outKept outcome = iota

	outRewritten

	outCleaned
)

func (m *Recorder) record(st *editstate.State, up editstate.Upload) (out outcome, err error) {
	st.Mu.Lock()
	defer st.Unlock()
	st.Unrecorded = nil
	defer func() {
		if err != nil && !errors.Is(err, ErrMD5) {
			st.Unrecorded = &up
		}
	}()
	if err = m.hook(stepRecord, ""); err != nil {
		return outKept, err
	}
	var done bool
	if out, done, err = m.vetUpload(st, up); done {
		return out, err
	}
	it := up.Item
	if up.Same {

		if err = editstate.SaveMtime(m.opt.Store, it.Ino, st.Mtime); err != nil {
			return outKept, err
		}
	}
	if err = editstate.MarkClean(m.opt.Store, it.Ino, up.Remote, up.SentMeta, up.Size); err != nil {
		return outKept, err
	}
	m.cleaned(it.Ino, st)
	if aerr := m.opt.Disk.Adopt(it.Ino, up.Size); aerr != nil {

		m.opt.Log.Warn("mark the uploaded content cached", "id", it.ID, "err", aerr)
	}
	return outCleaned, nil
}

func (m *Recorder) vetUpload(st *editstate.State, up editstate.Upload) (outcome, bool, error) {
	it := up.Item
	if it.Base > 0 {

		if err := m.work.DropBase(it.Ino); err != nil {
			return outKept, true, err
		}
	}
	if st.Gen != up.Gen {

		return outRewritten, true, m.opt.Marks.MarkCreated(it.Ino, up.Remote, up.SentMeta)
	}
	now, err := m.opt.Store.ByIno(it.Ino)
	if err != nil {
		return outKept, true, err
	}
	if now.RMD5 != up.Remote.MD5 && now.RVersion > up.Remote.Version {

		return outKept, true, m.opt.Marks.MarkCreated(it.Ino, up.Remote, up.SentMeta)
	}
	if up.Remote.MD5 != up.SentMD5 {
		if err = m.opt.Marks.MarkCreated(it.Ino, up.Remote, up.SentMeta); err != nil {
			return outKept, true, err
		}
		return outKept, true, fmt.Errorf("%w: sent %s, Drive has %s", ErrMD5, up.SentMD5, up.Remote.MD5)
	}
	st.MD5Fails = 0
	return 0, false, nil
}

func (m *Recorder) cleaned(ino stored.Ino, st *editstate.State) {
	st.Dirty = false
	st.Session, st.Unrecorded = false, nil
	st.Show()
	m.keeper.Count(st, stored.Item{})
	m.work.Forget(ino)

	go m.keeper.Forget(ino, st)
}

func (m *Recorder) gaveWay(ino stored.Ino, st *editstate.State) {
	if st.Dirty {
		m.cleaned(ino, st)
		return
	}
	st.Session, st.Unrecorded = false, nil
	go m.keeper.Forget(ino, st)
}

func (m *Recorder) moved(st *editstate.State, it stored.Item) {
	st.Session, st.Unrecorded = false, nil
	st.Dirty = true
	st.Show()
	m.keeper.Count(st, it)
}
