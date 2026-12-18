package foldercopy

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

var errNotUp = errors.New("the mount is not up yet")

func (m *Copies) CheckPlace(id, target string, mode folderlist.Mode) (string, error) {
	folders := m.Mount()
	if folders == nil {
		return "", errNotUp
	}
	f, err := folders.Folder(id)
	if err != nil {
		return "", err
	}
	free, placed, err := m.copier.Check(target, m.l.Source(f))
	if err != nil {
		return "", err
	}
	if mode == folderlist.Backup {
		if _, err := m.copier.List(placed, m.l.Source(f)); err != nil {
			return "", err
		}
		return placed, nil
	}
	tree, err := folders.CopyTree(id)
	if err != nil {
		return "", err
	}
	return placed, checkRoom(tree, placed, free)
}
