package linkedfolders

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

var ErrDriveSealed = errors.New("the whole of My Drive is sealed, and so is every binding in it: " +
	"mount unseal --drive opens it")

func (m *Manager) sealNew(id string, sealed bool) (func(), error) {
	folders := m.b.mounted()
	if !sealed || folders.SealedBy(id) == id {
		return func() {}, nil
	}
	if err := folders.SealFolder(id); err != nil {
		return nil, err
	}
	return func() {
		if err := folders.SwitchSeal(id, false); err != nil {
			m.l.Log().Error("take the mark to seal off a folder whose add failed", "id", id, "err", err)
		}
	}, nil
}

func (m *Manager) SetSealed(ctx context.Context, target string, on bool) error {
	if err := m.l.Refusal(); err != nil {
		return err
	}
	target = folderlist.PlaceOf(target)
	t, err := m.b.q.Acquire(ctx, true, actionqueue.SealMark, actionqueue.Place(target))
	if err != nil {
		return err
	}
	defer t.Done()
	folders, folder, err := m.sealAt(target, on)
	if err != nil {
		return err
	}
	return folders.SwitchSeal(folder, on)
}

func (m *Manager) sealAt(target string, on bool) (Mount, string, error) {
	rows := m.l.RowsNow()
	i := slices.IndexFunc(rows, func(r folderlist.Row) bool { return r.Target == target })
	if i < 0 {
		return nil, "", fmt.Errorf("%s is not in the list", target)
	}
	r := rows[i]
	if m.b.mounted() == nil {
		return nil, "", errNotUp
	}
	if root := m.sealedDrive(); !on && root != "" && root != r.Folder && m.inMyDrive(r) {
		return nil, "", ErrDriveSealed
	}
	return m.b.mounted(), r.Folder, nil
}

func (m *Manager) SetDriveSealed(on bool) error {
	if err := m.l.Refusal(); err != nil {
		return err
	}
	folders := m.b.mounted()
	if folders == nil {
		return errNotUp
	}
	root, err := folders.FolderAt(drivekinds.MyDriveName)
	if err != nil {
		return err
	}
	return folders.SwitchSeal(root, on)
}

func (m *Manager) sealedDrive() string {
	root, err := m.b.mounted().FolderAt(drivekinds.MyDriveName)
	if err != nil || m.b.mounted().SealedBy(root) != root {
		return ""
	}
	return root
}

func (m *Manager) inMyDrive(r folderlist.Row) bool {
	f, err := m.b.mounted().Folder(r.Folder)
	return err == nil && (f.Path == drivekinds.MyDriveName || strings.HasPrefix(f.Path, drivekinds.MyDriveName+"/"))
}
