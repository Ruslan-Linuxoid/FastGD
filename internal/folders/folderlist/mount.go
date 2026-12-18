package folderlist

import (
	"errors"
	"time"
)

type Folder struct {
	Path string

	Ino uint64

	Gone string
}

type CopyEntry struct {
	Path string
	ID   string
	Dir  bool

	Version string

	MD5   string
	Size  int64
	Mtime time.Time

	ReadOnly bool

	Ahead bool
}

var ErrNoRoot = errors.New("binding folders needs the daemon to start as root, as the systemd service starts it")
