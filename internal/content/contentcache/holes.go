package contentcache

import (
	"errors"
	"io/fs"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
)

func (e *evictions) punch(p string, s sparse.Span) error {

	fd, err := os.OpenFile(p, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer fd.Close()
	off := sparse.PageDown(s.Off)
	return e.c.opt.puncher.PunchHole(int(fd.Fd()), off, sparse.PageUp(s.End)-off)
}
