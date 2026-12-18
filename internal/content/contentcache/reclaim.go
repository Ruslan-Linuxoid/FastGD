package contentcache

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"golang.org/x/sys/unix"
)

const statBlock = 512

const reclaimAfter = 2 * time.Minute

func (e *evictions) reclaim() error {
	return filepath.WalkDir(e.c.opt.Dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:

			e.c.log.Warn("a part of the cache's directory cannot be read and is left as it is", "path", p, "err", err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		case d.IsDir():
			return nil
		}

		if err := e.reclaimFile(p, d); err != nil {
			e.c.log.Warn("a file of the cache's directory cannot be dealt with and is left as it is", "path", p, "err", err)
		}
		return nil
	})
}

const orphans = ".orphans"

func inOrphans(p string) bool { return filepath.Base(filepath.Dir(p)) == orphans }

func held(name string) bool { return strings.HasPrefix(name, HeldPrefix) }

func (c *Cache) CountStrays() error { return c.ev.countStrays() }

func (e *evictions) countStrays() error {
	return filepath.WalkDir(e.c.opt.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {

			e.c.log.Warn("a part of the cache's directory cannot be read and is not counted", "path", p, "err", err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || held(d.Name()) {
			return nil
		}
		if !inOrphans(p) {
			if known, err := e.c.opt.Records.Knows(d.Name()); err != nil || known {
				return err
			}
		}
		return e.stray(p)
	})
}

func (e *evictions) stray(p string) error {
	e.c.mu.Lock()
	_, counted := e.strays[p]
	if counted || e.made[filepath.Base(p)] {
		e.c.mu.Unlock()
		return nil
	}
	var st unix.Stat_t
	err := unix.Lstat(p, &st)
	if err != nil {
		e.c.mu.Unlock()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}

	n := st.Blocks*statBlock + sparse.Page()
	e.strays[p] = n
	e.c.mu.Unlock()
	e.c.room.Take(n)
	return nil
}

func (e *evictions) takePath(p string) {
	e.c.mu.Lock()
	n, stray := e.strays[p]
	if stray {
		delete(e.strays, p)
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			e.c.log.Warn("content that no item has stays under the path an item takes", "path", p, "err", err)
		}
	}
	e.c.mu.Unlock()
	if stray {
		e.c.room.Release(n)
	}
}

func (e *evictions) evictStrays(need int64) (int64, error) {
	e.c.mu.Lock()
	paths := slices.Sorted(maps.Keys(e.strays))
	e.c.mu.Unlock()
	var freed int64
	for _, p := range paths {
		if freed >= need {
			break
		}
		e.c.mu.Lock()
		n, stray := e.strays[p]
		var err error
		if stray {
			if err = os.Remove(p); errors.Is(err, fs.ErrNotExist) {
				err = nil
			}
			if err == nil {
				delete(e.strays, p)
			}
		}
		e.c.mu.Unlock()
		if err != nil {
			return freed, err
		}
		if !stray {
			continue
		}
		if inOrphans(p) {

			_ = os.Remove(filepath.Dir(p))
		}
		e.c.room.Release(n)
		freed += n
	}
	return freed, nil
}

func (e *evictions) reclaimFile(p string, d fs.DirEntry) error {
	e.c.mu.Lock()
	made := e.made[d.Name()]
	e.c.mu.Unlock()
	if made || held(d.Name()) {
		return nil
	}
	if inOrphans(p) {
		return e.stray(p)
	}
	it, err := e.c.opt.Records.ByID(d.Name())
	if errors.Is(err, database.ErrNotFound) {
		return e.stray(p)
	}
	if err != nil || it.ContentLocal() {
		return err
	}

	defer e.c.act(false, actionqueue.Invalidate, it.Ino).Done()
	e.c.mu.Lock()
	_, used := e.c.gens[it.Ino]
	e.c.mu.Unlock()
	if used {
		return nil
	}
	return e.trimToRecords(p, d, it)
}

func (e *evictions) trimToRecords(p string, d fs.DirEntry, it stored.Item) error {
	fi, err := d.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	recs, err := e.c.opt.Records.Pieces(it.Ino)
	if err != nil {
		return err
	}
	if len(recs) == 0 {
		return os.Remove(p)
	}
	var recorded sparse.Spans
	for _, r := range recs {
		recorded.Add(sparse.PieceSpan(r.Off, r.Len))
	}
	for _, gap := range recorded.Gaps(sparse.Span{Off: 0, End: fi.Size()}) {
		if err := e.punch(p, gap); err != nil {
			return fmt.Errorf("reclaim %s: %w", d.Name(), err)
		}
	}
	return nil
}
