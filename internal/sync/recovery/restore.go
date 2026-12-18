package recovery

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
	"golang.org/x/sys/unix"
)

type Restorer interface {
	Create(dir stored.Item, name string, kind drivekinds.Kind) (stored.Item, error)

	TakeContent(src string, it stored.Item, now time.Time, over bool) error

	Lost(l lostfound.Restored) error
}

const restoreOtherWhy = "the file did not reach Drive from the earlier state of the daemon, set aside as " +
	"untrustworthy, and another item lies at its path in Drive"

func Restore(store *database.Store, r Restorer, clk clock.Clock, log *slog.Logger) error {
	from, pending, err := store.GetState(statekeys.RestoreFrom)
	if err != nil || !pending {
		return err
	}
	old, err := database.OpenReadOnly(DBPath(from))
	if err != nil {
		log.Error("the database of the copy cannot be read: nothing is restored from it", "copy", from, "err", err)
		return finish(store)
	}
	defer old.Close()
	files, err := unsent(old)
	if err != nil {
		log.Error("the copy does not tell what had not reached Drive: nothing is restored from it", "copy", from, "err",
			err)
		return finish(store)
	}
	rs := restorer{store: store, clock: clk}
	restored, left, again := 0, 0, false
	for _, it := range files {
		done, err := rs.settle(r, old, from, it)
		switch {
		case err != nil:
			left++
			again = again || !forGood(err)
			log.Error("a file that had not reached Drive is not restored and stays in the copy", "copy", from, "id", it.ID,
				"name", it.Name, "err", err)
		case done:
			restored++
		}
	}
	log.Warn("restored from the copy of the state what had not reached Drive", "copy", from, "files", restored,
		"left_in_the_copy", left, "tried_again_at_the_next_start", again)
	if again {
		return nil
	}
	return finish(store)
}

type restorer struct {
	store *database.Store
	clock clock.Clock
}

type restoring struct {
	src  string
	it   stored.Item
	size int64
	was  string
	dirs []string
	now  time.Time
}

func (f restoring) lost(it stored.Item, dirs []string, name, why string) lostfound.Restored {
	return lostfound.Restored{Src: f.src, Size: f.size, Item: it, Dirs: dirs, Name: name, Was: f.was, Why: why,
		Now: f.now}
}

func (rs restorer) file(r Restorer, old *database.ReadOnly, from string, it stored.Item) (bool, error) {
	f, found, err := rs.open(old, from, it)
	if !found || err != nil {
		return false, err
	}
	lacks, err := lacksBase(f.src, it, f.size)
	if err != nil {
		return false, err
	}
	if lacks && !it.Lost {

		return true, r.Lost(f.lost(it, f.dirs, lostfound.Conflicted(it.Name, f.now),
			"the file did not reach Drive from the earlier state of the daemon, set aside as untrustworthy; the parts of "+
				"the Drive version the change was made on are not in the copy, zeros stand in their place"))
	}
	if it.Lost {

		return true, r.Lost(f.lost(it, f.dirs[min(1, len(f.dirs)):], it.Name,
			"the file was in the Lost and Found of the earlier state of the daemon, which is set aside as "+
				"untrustworthy"))
	}
	return rs.byPlace(r, f)
}

func (rs restorer) open(old *database.ReadOnly, from string, it stored.Item) (restoring, bool, error) {

	if !driveapi.ValidID(strings.TrimSuffix(it.ID, filepath.Ext(it.ID))) {
		return restoring{}, false, fmt.Errorf("%w: %q", errNoFileID, it.ID)
	}
	src := contentcache.PathIn(ContentDir(from), it.ID)
	fi, err := os.Lstat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return restoring{}, false, nil
	}
	if err != nil {
		return restoring{}, false, err
	}
	was, err := old.LastPath(it.ID)
	if err != nil {
		return restoring{}, false, err
	}
	f := restoring{src: src, it: it, size: fi.Size(), was: was, dirs: lostfound.PathDirs(was), now: rs.clock.Now()}
	return f, true, nil
}

func (rs restorer) byPlace(r Restorer, f restoring) (bool, error) {
	dir, err := rs.dirs(r, f.dirs)
	if errors.Is(err, syscall.ENOTDIR) {
		return true, rs.conflicted(r, f)
	}
	if err != nil {
		return false, err
	}
	target, err := rs.store.Lookup(dir.ID, f.it.Name)
	switch {
	case errors.Is(err, database.ErrNotFound):
		return rs.make(r, f, dir)
	case err != nil:
		return false, err
	case rs.madeHere(f, dir, target):

		return true, rs.take(r, f, target, false)
	case target.Kind == drivekinds.KindFile && target.ID == f.it.ID && target.MD5 == f.it.MD5 && !target.ContentLocal():

		return true, rs.take(r, f, target, true)
	}
	return true, rs.conflicted(r, f)
}

func (rs restorer) take(r Restorer, f restoring, it stored.Item, over bool) error {
	it.Size, it.Mtime = f.size, f.it.Mtime
	return r.TakeContent(f.src, it, f.now, over)
}

func (rs restorer) conflicted(r Restorer, f restoring) error {
	return r.Lost(f.lost(f.it, f.dirs, lostfound.Conflicted(f.it.Name, f.now), restoreOtherWhy))
}

func (rs restorer) dirs(r Restorer, dirs []string) (stored.Item, error) {
	from := drivekinds.TopID
	if len(dirs) == 0 || !slices.Contains([]string{drivekinds.MyDriveName, drivekinds.SharedWithMeName,
		drivekinds.SharedDrivesName}, dirs[0]) {
		root, err := statekeys.ReadRoot(rs.store.Read())
		if err != nil {
			return stored.Item{}, err
		}
		from = root
	}
	dir, err := rs.store.ByID(from)
	if err != nil {
		return stored.Item{}, err
	}
	for _, name := range dirs {
		next, err := rs.store.Lookup(dir.ID, name)
		if errors.Is(err, database.ErrNotFound) {
			next, err = r.Create(dir, name, drivekinds.KindDir)
		}
		if err != nil {
			return stored.Item{}, err
		}
		if next.Kind != drivekinds.KindDir {
			return stored.Item{}, syscall.ENOTDIR
		}
		dir = next
	}
	return dir, nil
}

func lacksBase(src string, it stored.Item, size int64) (bool, error) {
	base := min(it.Base, size)
	if base == 0 {
		return false, nil
	}
	if it.BaseTail {
		return true, nil
	}

	fd, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer fd.Close()
	hole, err := unix.Seek(int(fd.Fd()), 0, unix.SEEK_HOLE)
	if err != nil {
		return false, err
	}
	return hole < base, nil
}
