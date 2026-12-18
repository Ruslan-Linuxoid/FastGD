package filesystem

import (
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

func (f *nodes) Readlink(ino uint64) (string, error) {
	it, err := f.look.item(ino)
	if err != nil {
		return "", err
	}
	if it.Kind != drivekinds.KindShortcut {
		return "", syscall.EINVAL
	}
	link, err := f.store.db.Link(it)
	if err != nil {
		return "", errno(err)
	}
	if len(link) >= maxLink {

		return "", syscall.ENAMETOOLONG
	}
	return link, nil
}

const maxLink = 4096
