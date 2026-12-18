package contentcache

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/cacheroom"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func New(o Options) (*Cache, error) {
	if o.Queue == nil {
		return nil, errors.New("no action queue")
	}
	if err := mkdirSynced(o.Dir, diskio.Background); err != nil {
		return nil, err
	}
	if o.puncher == nil {
		o.puncher = sparse.System{}
	}
	found, first, err := agreeUnit(o)
	if err != nil {
		return nil, err
	}
	opened := false
	defer func() {

		if first && !opened {
			sparse.Forget()
		}
	}()
	logUnit(o, found)
	if err := removeHeld(o.Dir); err != nil {
		return nil, err
	}
	setDefaults(&o)
	pieces, err := o.Records.CachedPieces()
	if err != nil {
		return nil, err
	}
	c, err := openRoom(o, cleanRoom(pieces))
	if err != nil {
		return nil, err
	}
	c.dl.wg.Add(1)
	go c.ev.keep()
	opened = true
	return c, nil
}

func agreeUnit(o Options) (found int64, first bool, err error) {
	found, err = sparse.FindUnit(o.Dir, o.puncher)
	if err != nil {
		return 0, false, err
	}
	if o.HoleUnit != 0 {
		if o.HoleUnit < found || o.HoleUnit%found != 0 || !sparse.Countable(o.HoleUnit) {
			return 0, false, fmt.Errorf("the unit of holes asked for, %d, is no multiple of the file system's %d that "+
				"the cache can count by", o.HoleUnit, found)
		}
		found = o.HoleUnit
	}
	first, held := sparse.Agree(found)
	if held != found {
		return 0, false, fmt.Errorf("%s keeps holes by %d bytes, and a cache of this process counts by %d", o.Dir,
			found, held)
	}
	return found, first, nil
}

func logUnit(o Options, found int64) {
	if found != sparse.DefaultUnit {
		o.Log.Warn("the file system of the cache keeps the holes of a file by units other than 4 KiB: the cache counts by "+
			"them", "dir", o.Dir, "unit", found, "portion", sparse.PortionOf(found))
	} else {
		o.Log.Info("the file system of the cache keeps the holes of a file by 4 KiB", "dir", o.Dir, "portion",
			sparse.PortionOf(found))
	}
}

func removeHeld(dir string) error {
	held, _ := filepath.Glob(filepath.Join(dir, HeldPrefix+"*"))
	for _, p := range held {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}

func setDefaults(o *Options) {
	o.Clock = cmp.Or[clock.Clock](o.Clock, clock.Real{})
}

func openRoom(o Options, used int64) (*Cache, error) {
	bg, stop := context.WithCancel(context.Background())
	c := &Cache{opt: o, log: o.Log, gens: map[stored.Ino]*gen{}, q: o.Queue}
	c.dl = &downloads{c: c, bg: bg, stopBg: stop, sem: make(chan struct{}, prefetchWorkers),
		fetching: map[*gen]struct{}{}}
	c.ev = &evictions{c: c, made: map[string]bool{}, barred: map[string]bool{}, strays: map[string]int64{}}
	c.ck = &checks{c: c, heard: make(chan struct{}, 1)}
	c.dl.meter.SetLimit(o.MaxSpeed)
	room, err := cacheroom.Open(cacheroom.Options{Dir: o.Dir, Size: o.Size, MinLimit: o.MinLimit, MinFree: o.MinFree,
		Unit: sparse.Page(), Disk: o.Disk, Tell: o.Tell, Clock: o.Clock, Log: o.Log, Records: o.Records}, used)
	if err != nil {
		stop()
		return nil, err
	}
	c.room = room
	c.ev.refresh(true)
	return c, nil
}
