package linkedfolders

import (
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

const AddedListed Added = "approved: the folder of the list there is bound or copied at the next look"

func (m *Manager) listedAt(path, target string, mode folderlist.Mode) (bool, error) {
	rows := m.l.RowsNow()
	i := slices.IndexFunc(rows, func(r folderlist.Row) bool { return folderlist.AtPlace(r.Target, target) })
	if i < 0 || rows[i].Mode != mode || rows[i].State == folderlist.Ignored {
		return false, nil
	}
	at := rows[i]
	id, err := m.folderAt(path)
	if err != nil || id != at.Folder {
		return false, err
	}
	m.b.untold(at.Target)
	return true, nil
}
