package linkedfolders

import (
	"fmt"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

func (m *Manager) addCopy(path, target string, mode folderlist.Mode, sealed bool) (Added, error) {
	id, target, err := m.copyOf(path, target, mode)
	if err != nil {
		return "", err
	}
	row := folderlist.Row{Folder: id, Target: target, Mode: mode, State: folderlist.Pending}
	unseal, err := m.sealNew(id, sealed)
	if err != nil {
		return "", err
	}
	if m.copies.Ready() {
		row.State = folderlist.Bound
	}
	if err := m.appended(row); err != nil {
		unseal()
		return "", err
	}
	if row.State == folderlist.Pending {
		return AddedCopyPending, nil
	}
	select {
	case m.kick <- struct{}{}:
	default:
	}
	return AddedCopied, nil
}

func (m *Manager) copyOf(path, target string, mode folderlist.Mode) (string, string, error) {
	id, err := m.folderAt(path)
	if err != nil {
		return "", "", err
	}
	target, err = m.checkCopyTarget(target)
	if err != nil || !m.copies.Ready() {

		return id, target, err
	}
	placed, err := m.copies.CheckPlace(id, target, mode)
	if err != nil {
		return "", "", err
	}
	if placed != target {

		if _, err := m.checkCopyTarget(placed); err != nil {
			return "", "", err
		}
	}
	return id, placed, nil
}

func (m *Manager) checkCopyTarget(target string) (string, error) {
	if !filepath.IsAbs(target) {
		return "", fmt.Errorf("%s: %w: not an absolute path", target, folderlist.ErrPlaceTaken)
	}
	target = filepath.Clean(target)

	place, mnt := mounttable.Reached(target), mounttable.Reached(m.l.MountPoint())
	if folderlist.Within(place, mnt) || folderlist.Within(mnt, place) {
		return "", fmt.Errorf("%s: %w: it holds the mount of the daemon or is inside it", target, folderlist.ErrPlaceTaken)
	}
	for _, r := range m.l.RowsNow() {
		if folderlist.Within(target, r.Target) || folderlist.Within(r.Target, target) {
			return "", fmt.Errorf("%s: %w: it holds the place of another binding or is inside it, %s", target,
				folderlist.ErrPlaceTaken, r.Target)
		}
	}
	return target, nil
}
