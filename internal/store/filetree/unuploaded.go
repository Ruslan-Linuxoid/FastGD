package filetree

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const unuploaded = `(dirty = 1 OR r_exists = 0) AND lost = 0`

func (t Tree) Unuploaded() ([]stored.Item, error) {
	out, err := database.ItemsWhere(t.s.Read(), unuploaded+` AND trashed = 0 AND kind IN (?, ?)`,
		drivekinds.KindFile, drivekinds.KindDir)
	if err != nil {
		return nil, fmt.Errorf("unuploaded: %w", err)
	}
	return out, nil
}

func (t Tree) UnuploadedPaths() (map[stored.Ino]string, error) {
	items, err := t.Unuploaded()
	if err != nil {
		return nil, err
	}
	paths := make(map[stored.Ino]string, len(items))
	for _, it := range items {
		if paths[it.Ino], err = t.s.LastPath(it.ID); err != nil {
			return nil, err
		}
	}
	return paths, nil
}
