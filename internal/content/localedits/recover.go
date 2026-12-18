package localedits

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var errNotTakenUp = errors.New("the state of the file after the last run is not taken up")

func (m *takeUps) Recover() error {
	items, err := m.opt.Store.Dirty()
	if err != nil {
		return err
	}
	for _, it := range items {
		err := m.takeUp(it)
		if errors.Is(err, errNotTakenUp) {
			m.opt.Log.Error("the cached content of a dirty file cannot be looked at: it stays out of Drive until it can", "id",
				it.ID, "name", it.Name, "err", err)
			m.keeper.SetNotTakenUp(it.Ino, true)

			st := m.keeper.Lock(it)
			m.keeper.Count(st, it)
			st.Unlock()
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

const (
	StepSize = "size"

	StepResume = "resume"

	stepRecord = "record"

	stepFetch = "fetch base"

	stepLook = "look "

	stepFlush = "flush "
)

func IsStep(step string) bool {
	if strings.HasPrefix(step, stepLook) || strings.HasPrefix(step, stepFlush) {
		return true
	}
	return slices.Contains([]string{StepSize, StepResume, stepRecord, stepFetch}, step)
}

func (m *takeUps) takeUp(it stored.Item) error {
	size, written, err := m.onDisk(it)
	if err != nil {
		return err
	}
	mtime := it.Mtime
	if size != it.Size {

		mtime = DriveTime(written)
	}

	if err := editstate.SetLocal(m.opt.Store, it.Ino, size, mtime, it.Gen, time.Time{}); err != nil {
		return err
	}
	if size != it.Size && m.opt.Shown != nil {
		m.opt.Shown.Restated(it.Ino)
	}
	it.Size, it.Mtime = size, mtime
	if err := m.resumeUp(it, size); err != nil {
		return err
	}
	ses, err := m.opt.Marks.UploadSession(it.Ino)
	if err != nil {
		return err
	}

	st := m.keeper.Lock(it)
	st.Size, st.Mtime, st.Session = size, mtime, ses.Address != ""
	st.Show()
	m.keeper.Count(st, it)
	st.Unlock()
	m.keeper.SetNotTakenUp(it.Ino, false)
	return nil
}

func (m *takeUps) onDisk(it stored.Item) (int64, time.Time, error) {
	size, written, err := m.opt.Local.LocalStat(it.ID)
	if err == nil {
		err = m.hook(StepSize, "")
	}
	switch {
	case errors.Is(err, fs.ErrNotExist) && !it.RExists:

		if err := m.opt.Local.CreateLocal(it.ID); err != nil {
			return 0, time.Time{}, fmt.Errorf("%w: no content in the cache, and none can be made: %w", errNotTakenUp,
				err)
		}
		return 0, it.Mtime, nil
	case errors.Is(err, fs.ErrNotExist):

		return 0, time.Time{}, fmt.Errorf("%w: its cached content is lost", errNotTakenUp)
	case err != nil:
		return 0, time.Time{}, fmt.Errorf("%w: %w", errNotTakenUp, err)
	}
	return size, written, nil
}

func (m *takeUps) resumeUp(it stored.Item, size int64) error {

	if err := m.hook(StepResume, ""); err != nil {
		return err
	}
	if err := m.work.ResumeLocal(it.Ino, min(it.Base, size), it.BaseTail); err != nil {
		return err
	}
	if it.Base > 0 {
		m.basis.wantBase(it.Ino)
	}
	return nil
}

func (m *takeUps) TakenUp(it stored.Item) (stored.Item, error) {
	if !m.keeper.NotTakenUp(it.Ino) {
		return it, nil
	}
	m.takingUp.Lock()
	defer m.takingUp.Unlock()
	if m.keeper.NotTakenUp(it.Ino) {
		if err := m.takeUp(it); err != nil {
			return it, err
		}
	}
	return m.opt.Store.ByIno(it.Ino)
}

func (m *takeUps) Restore(it stored.Item, src string, now time.Time, over bool) error {
	if over {
		if err := m.opt.Disk.Remove(it.Ino, it.ID); err != nil {
			return err
		}
		if err := editstate.MarkDirty(m.opt.Store, it.Ino, 0, false, false, now); err != nil {
			return err
		}
	}
	if err := m.opt.Local.TakeFrom(src, it.ID); err != nil {
		return err
	}
	return editstate.SetLocal(m.opt.Store, it.Ino, it.Size, it.Mtime, it.Gen+1, now)
}

func (m *takeUps) Create(id string) error { return m.opt.Local.CreateLocal(id) }
