package contentcache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
)

func (d *downloads) openForWrite(p string, who diskio.Who) (*os.File, bool, error) {
	d.c.ev.takePath(p)
	if err := mkdirSynced(filepath.Dir(p), who); err != nil {
		return nil, false, err
	}

	fd, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {

		fd, err = os.OpenFile(p, os.O_RDWR, 0)
		return fd, false, err
	}
	if err != nil {
		return nil, false, err
	}
	if err := diskio.SyncDir(filepath.Dir(p), who); err != nil {
		fd.Close()
		return nil, false, err
	}
	return fd, true, nil
}

func mkdirSynced(dir string, who diskio.Who) error {
	err := os.Mkdir(dir, 0o700)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		if err := mkdirSynced(filepath.Dir(dir), who); err != nil {
			return err
		}
		err = os.Mkdir(dir, 0o700)
	}
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return diskio.SyncDir(filepath.Dir(dir), who)
}
