package modeswitch

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func keptFull(r folderlist.Row, e roothelper.LocalEntry, holds bool, err error) bool {
	return r.Mode == folderlist.Download && e.Dir && holds && errors.Is(err, roothelper.ErrNotEmpty)
}

func (m *Switch) takeOff(r folderlist.Row, src string, e roothelper.LocalEntry,
	ours func(roothelper.LocalEntry) (bool, string), holds bool) (bool, error) {
	held, sum := ours(e)
	if e.Link || e.Skipped || !held && !roothelper.Temp(e.Rel) {
		return true, nil
	}
	step := roothelper.CopyStep{Op: roothelper.StepDel, Root: r.Target, Rel: e.Rel, Source: src, Dir: e.Dir}
	if !e.Dir {

		step.Left, step.MD5 = &e, sum
	}
	_, err := m.c.Steps().Step(step)
	switch {
	case err == nil:
		return false, nil
	case keptFull(r, e, holds, err):
		return true, nil
	}
	m.c.Failed(r.Target, e.Rel, "take "+e.Rel+" off the place of a copy turned stream", err)
	return true, err
}
