package filesystem

import (
	"cmp"
	"path"
	"strconv"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (f *FS) CopyTree(id string) ([]folderlist.CopyEntry, error) {
	var out []folderlist.CopyEntry
	err := f.copyTree(id, "", &out)
	return out, err
}

func (f *FS) copyTree(id, dir string, out *[]folderlist.CopyEntry) error {
	entries, err := f.store.Children(id)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := path.Join(dir, e.Display)
		if e.Kind == drivekinds.KindShortcut {
			continue
		}
		if e.Kind != drivekinds.KindDir {
			*out = append(*out, f.copyEntry(e, p))
			continue
		}
		*out = append(*out, folderlist.CopyEntry{Path: p, ID: e.ID, Dir: true, Mtime: e.Mtime})
		if err := f.copyTree(e.ID, p, out); err != nil {
			return err
		}
	}
	return nil
}

func (f *FS) copyEntry(e stored.Entry, p string) folderlist.CopyEntry {
	a := f.look.attrOf(e.Item, e.Link)
	version := cmp.Or(e.RMD5, strconv.FormatInt(e.RMtime.UnixNano(), 10))
	return folderlist.CopyEntry{Path: p, ID: e.ID, Version: version, MD5: e.ContentMD5(), Size: a.Size, Mtime: a.Mtime,
		ReadOnly: a.Mode&writeBits == 0, Ahead: e.ContentLocal()}
}
