package foldercopy

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type StepTaker interface {
	Check(root, source string) (int64, string, error)

	Step(step roothelper.CopyStep) (string, error)

	PlaceFile(step roothelper.CopyStep) (roothelper.LocalEntry, error)

	List(root, source string) ([]roothelper.LocalEntry, error)

	Sum(root, source, rel string) (string, error)

	SumOf(source string) (string, error)

	Put(step roothelper.PutStep) (to, sum string, err error)
}

func (m *Copies) CopyRows() []folderlist.Row {
	var out []folderlist.Row
	for _, r := range m.l.Rows() {
		if r.Mode != folderlist.Stream && r.State == folderlist.Bound {
			out = append(out, r)
		}
	}
	return out
}

func (m *Copies) listed(r folderlist.Row) bool { return slices.Contains(m.l.RowsNow(), r) }

func (m *Copies) keepState(r folderlist.Row, what string, save func() error) {
	m.l.Lock()
	defer m.l.Unlock()
	if !slices.Contains(m.CopyRows(), r) {
		return
	}
	if err := save(); err != nil {
		m.Failed(r.Target, "", what, err)
		return
	}

	m.copyMu.Lock()
	delete(m.copyRefused, r.Target)
	delete(m.copyTold, r.Target+"\x00")
	m.copyMu.Unlock()
}

func (m *Copies) succeeded(target, id string) {
	m.copyMu.Lock()
	delete(m.copyTold, target+"\x00"+id)
	m.copyMu.Unlock()
}

func (m *Copies) Failed(target, id, what string, err error) {
	key := target + "\x00" + id
	m.copyMu.Lock()
	defer m.copyMu.Unlock()

	if errors.Is(err, folderlist.ErrNotApproved) {
		m.copyRefused[target] = err.Error()
	}
	if m.copyTold[key] == err.Error() {
		return
	}
	m.copyTold[key] = err.Error()
	m.l.Log().Error(what, "at", target, "err", err)
}

const (
	mib      = 1 << 20
	copyRoom = 500 * mib
)

func checkRoom(tree []folderlist.CopyEntry, target string, free int64) error {
	var size int64
	for _, e := range tree {
		if !e.Dir {
			size += e.Size
		}
	}
	if need := size + copyRoom; free < need {
		return fmt.Errorf("%w: the copy needs %d bytes (%d MiB): %d bytes of the folder and %d MiB to spare, "+
			"and the disk of %s has %d bytes (%d MiB) free", ErrNoRoom, need, need/mib, size, copyRoom/mib, target, free,
			free/mib)
	}
	return nil
}

var ErrNoRoom = errors.New("no room for the copy")
