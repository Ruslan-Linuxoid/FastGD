package localcontent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type Cache interface {
	Path(id string) string

	Create(id string) (*os.File, error)

	Clear(id string, who diskio.Who) error

	Mark(id string) bool
	Unmark(id string)

	Bar(id string)

	Hold(outer bool, inos ...stored.Ino) *actionqueue.Ticket

	Load(ino stored.Ino) error
	Replace(gone stored.Ino, as string) error
}

type Content struct {
	cache Cache
}

func New(cache Cache) *Content { return &Content{cache: cache} }

func (c *Content) Path(id string) string { return c.cache.Path(id) }

func (c *Content) PutLocal(id string, content []byte) error {
	fd, err := c.cache.Create(id)
	if err != nil {
		return err
	}
	defer fd.Close()
	if err := fd.Truncate(0); err != nil {
		return err
	}
	if _, err := diskio.WriteAt(fd, content, 0, diskio.Background); err != nil {
		return err
	}
	if err := diskio.Sync(fd, diskio.Background); err != nil {
		return err
	}
	return nil
}

func (c *Content) CreateLocal(id string) error {
	fd, err := c.cache.Create(id)
	if err != nil {
		return err
	}
	return fd.Close()
}

func (c *Content) OpenWrite(id string) (*os.File, error) {
	return os.OpenFile(c.cache.Path(id), os.O_RDWR, 0)
}

func (c *Content) TakeFrom(src, id string) error {
	if err := c.CreateLocal(id); err != nil {
		return err
	}
	p := c.cache.Path(id)
	if err := os.Rename(src, p); err != nil {
		return err
	}
	return errors.Join(diskio.SyncDir(filepath.Dir(src), diskio.Background),
		diskio.SyncDir(filepath.Dir(p), diskio.Background))
}

func (c *Content) LinkFrom(src, id string) error {
	beside := id + ".link"
	if !c.cache.Mark(beside) {
		defer c.cache.Unmark(beside)
	}
	tmp, p := c.cache.Path(beside), c.cache.Path(id)
	if err := removeName(tmp); err != nil {
		return err
	}
	if err := os.Link(src, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return diskio.SyncDir(filepath.Dir(p), diskio.Background)
}

func (c *Content) Drop(id string) error { return os.Remove(c.cache.Path(id)) }

func (c *Content) SyncLocal(id string, who diskio.Who) error {
	fd, err := os.OpenFile(c.cache.Path(id), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	err = diskio.DataSync(fd, who)
	if cerr := fd.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("sync %s: %w", id, err)
	}
	return nil
}

func (c *Content) OpenLocal(id string) (*os.File, error) {
	fd, err := os.Open(c.cache.Path(id))
	if err != nil {
		return nil, err
	}
	return fd, nil
}

func (c *Content) LocalStat(id string) (int64, time.Time, error) {
	fi, err := os.Stat(c.cache.Path(id))
	if err != nil {
		return 0, time.Time{}, err
	}
	return fi.Size(), fi.ModTime(), nil
}

func (c *Content) LinkLocal(ino stored.Ino, id, as string) (err error) {
	defer c.cache.Hold(false, ino).Done()

	if err := c.cache.Clear(as, diskio.Background); err != nil {
		return err
	}
	if err := removeName(c.cache.Path(as)); err != nil {
		return err
	}
	if !c.cache.Mark(as) {
		defer unmarkUnless(c.cache, as, &err)
	}
	if err = os.Link(c.cache.Path(id), c.cache.Path(as)); err != nil {
		return err
	}
	return diskio.SyncDir(filepath.Dir(c.cache.Path(as)), diskio.Background)
}

func (c *Content) UnlinkLocal(ino stored.Ino, id string) error {
	defer c.cache.Hold(false, ino).Done()
	c.cache.Unmark(id)
	if err := removeName(c.cache.Path(id)); err != nil {
		c.cache.Bar(id)
		return err
	}
	return nil
}

func (c *Content) UnlinkShared(id, as string) error {
	a, err := os.Stat(c.cache.Path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	if b, err := os.Stat(c.cache.Path(as)); err != nil || !os.SameFile(a, b) {
		return nil
	}
	return c.UnlinkLocal(0, id)
}

func (c *Content) SwapLocal(ino stored.Ino, id string, gone stored.Ino, as string, commit func() error) error {

	if err := c.cache.Load(gone); err != nil {
		return err
	}

	was := c.cache.Mark(id)
	defer c.cache.Hold(true, ino, gone).Done()
	if err := commit(); err != nil {
		if !was {
			c.cache.Unmark(id)
		}
		return err
	}
	if err := c.cache.Replace(gone, as); err != nil {
		return err
	}
	return c.MoveLocal(id, as, diskio.Program)
}

func (c *Content) MoveLocal(id, as string, who diskio.Who) error {
	if err := c.cache.Clear(as, who); err != nil {
		return err
	}
	was := c.cache.Mark(as)
	err := os.Rename(c.cache.Path(id), c.cache.Path(as))
	gone := errors.Is(err, fs.ErrNotExist)
	if err != nil && !was {
		c.cache.Unmark(as)
	}
	if err != nil && !gone {
		return err
	}
	c.cache.Unmark(id)
	if gone {
		return nil
	}
	if err := diskio.SyncDir(filepath.Dir(c.cache.Path(id)), who); err != nil {
		return err
	}
	return diskio.SyncDir(filepath.Dir(c.cache.Path(as)), who)
}

func removeName(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func unmarkUnless(cache Cache, as string, err *error) {
	if *err != nil {
		cache.Unmark(as)
	}
}
