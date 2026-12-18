package foldercopy

import (
	"context"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type Mount interface {
	Folder(id string) (folderlist.Folder, error)
	CopyTree(id string) ([]folderlist.CopyEntry, error)
	SealedBy(id string) string
	Polled() bool
	UnsentBelow(id string) (bool, error)
	ReadOnly() bool
	TrashBelow(ctx context.Context, id, rel string) error
	ShelveWritten(ctx context.Context, id, rel string, write func() error) error
}

func (m *Copies) Mounted(mount Mount) { m.mount.Store(&mount) }

func (m *Copies) Mount() Mount {
	if mount := m.mount.Load(); mount != nil {
		return *mount
	}
	return nil
}
