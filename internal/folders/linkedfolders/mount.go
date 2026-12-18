package linkedfolders

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
)

type Mount interface {
	foldercopy.Mount
	FolderAt(path string) (string, error)
	SealFolder(id string) error
	SwitchSeal(id string, on bool) error
}

var errNotUp = errors.New("the mount is not up yet")

func (b *bindings) mounted() Mount {
	if mount := b.mount.Load(); mount != nil {
		return *mount
	}
	return nil
}

func (m *Manager) folderAt(path string) (string, error) {
	mount := m.b.mounted()
	if mount == nil {
		return "", errNotUp
	}
	return mount.FolderAt(path)
}
