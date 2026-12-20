package linkedfolders_test

import (
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

type standMounts struct{ s *stand }

func (m standMounts) IsOurs(dir string) bool {
	return m.s.everywhere || mounttable.Table{}.IsOurs(dir)
}

const standDev = 1

func (m standMounts) Top(dir string) (mounttable.Mount, error) {
	if dir == m.s.mnt {
		return mounttable.Mount{Dev: standDev, Root: "/", Type: mounttable.MountType}, nil
	}
	if mount, ok := m.s.shows[dir]; ok {
		return mount, nil
	}
	return mounttable.Mount{}, os.ErrNotExist
}
