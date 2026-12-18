package roothelper

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

const (
	opBind  = "bind"
	opWatch = "watch"
)

var copySteps = []string{copyFile, copyDir, copyMode, copyDel}

func (h *helper) approvedFor(target, op string) error {
	copies := []folderlist.Mode{folderlist.Download, folderlist.Backup, folderlist.Mirror}
	switch op {
	case opBind:
		return h.approved(target, folderlist.Stream)
	case opWatch:
		return h.approved(target, folderlist.Backup, folderlist.Mirror)
	case copyCheck:
		return h.approved(target, copies...)
	}
	err := h.approved(target, stepModes(op)...)
	if err == nil || (op != backupList && op != copyDel) || h.approved(target, folderlist.Stream) != nil {
		return err
	}
	return h.approved(target, copies...)
}

func stepModes(op string) []folderlist.Mode {
	switch op {
	case backupList, backupSum:
		return []folderlist.Mode{folderlist.Download, folderlist.Backup, folderlist.Mirror}
	case backupPut:
		return []folderlist.Mode{folderlist.Backup, folderlist.Mirror}
	}
	return []folderlist.Mode{folderlist.Download, folderlist.Mirror}
}

type approvals interface {
	Allows(target string, modes ...folderlist.Mode) error
}

func (h *helper) approved(target string, modes ...folderlist.Mode) error {
	if h.places == nil {
		return fmt.Errorf("%s: %w", target, folderlist.ErrNotApproved)
	}
	return h.places.Allows(target, modes...)
}
