package contentcache

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"golang.org/x/sys/unix"
)

func (d *downloads) fill(ctx context.Context, g *gen, f File, fl *fetch) error {
	sl := &prefetchSlot{c: d.c, fl: fl}
	defer sl.leave()
	if err := sl.enter(ctx); err != nil {
		return err
	}
	if fl.prefetch && d.c.room.LowDisk() {
		return ErrLowDisk
	}

	n := sparse.PageUp(fl.Len()) + sparse.Page()
	fl.reserved.Store(n)
	d.c.room.Take(n)
	atStep(d, stepRoomTaken, f.Ino)
	fd, err := d.openPiece(g, f)
	if err != nil {
		return err
	}
	fl.setFD(fd)
	sk := &sink{c: d.c, f: f, fl: fl, fd: fd, pos: fl.Off}
	err = d.pull(ctx, sl, sk)
	if sk.pos > fl.Off {
		d.meter.Leave(clock.Real{}.Now())
	}
	if err == nil && sk.pos != fl.End {
		err = fmt.Errorf("%s at %d: got %d bytes, want %d", f.ID, fl.Off, sk.pos-fl.Off, fl.Len())
	}
	return err
}

type prefetchSlot struct {
	c  *Cache
	fl *fetch

	held bool
}

func (sl *prefetchSlot) enter(ctx context.Context) error {
	if !sl.fl.prefetch {
		return nil
	}
	select {
	case sl.c.dl.sem <- struct{}{}:
		sl.held = true
	case <-sl.fl.wanted:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func (sl *prefetchSlot) leave() {
	if sl.held {
		<-sl.c.dl.sem
		sl.held = false
	}
}

type sink struct {
	c   *Cache
	f   File
	fl  *fetch
	fd  *os.File
	pos int64
}

func (sk *sink) write(b []byte) error {
	n := int64(len(b))
	if n > sk.fl.End-sk.pos {
		return fmt.Errorf("%s at %d: more bytes than asked for", sk.f.ID, sk.fl.Off)
	}
	if _, err := diskio.WriteAt(sk.fd, b, sk.pos, diskio.Background); err != nil {
		return fmt.Errorf("write %s at %d: %w", sk.f.ID, sk.pos, err)
	}
	sk.c.dl.meter.Arrive(len(b), sk.pos == sk.fl.Off, clock.Real{}.Now())
	sk.pos += n
	sk.fl.progress(n)
	return nil
}

func (d *downloads) pull(ctx context.Context, sl *prefetchSlot, sk *sink) error {
	fl := sl.fl
	for wait, slept := TaskRetryFirst, time.Duration(0); ; wait = min(wait*2, TaskRetryMax) {
		err := d.c.opt.Source.Download(d.meter.Trace(ctx), sk.f.ID, sk.f.Rev, sk.pos, fl.End-sk.pos, sk.write)
		again := err != nil && fl.prefetch && !fl.isWanted() && slept < TaskRetryMax && sk.pos < fl.End &&
			driveerrors.Passing(err)
		if !again {
			return err
		}
		sl.leave()
		if cerr := sl.pause(ctx, wait); cerr != nil {
			return cerr
		}
		slept = wait
	}
}

func (sl *prefetchSlot) pause(ctx context.Context, wait time.Duration) error {
	t := sl.c.opt.Clock.NewTimer(wait)
	select {
	case <-t.C():
	case <-sl.fl.wanted:
	case <-ctx.Done():
	}
	t.Stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	return sl.enter(ctx)
}

var errBarred = errors.New("the name of the fileId in the cache holds the content of another file until the next start")

func (d *downloads) openPiece(g *gen, f File) (*os.File, error) {
	d.c.mu.Lock()
	barred := d.c.ev.barred[f.ID]
	d.c.mu.Unlock()
	if barred {
		return nil, fmt.Errorf("download %s: %w", f.ID, errBarred)
	}
	p := d.c.path(f.ID)
	d.c.ev.takePath(p)
	defer d.c.act(false, actionqueue.Download, f.Ino).Done()
	if !d.isCurrent(g, f.Ino) {
		return nil, errSwitched
	}

	fd, err := os.OpenFile(p, os.O_RDWR, 0)
	if !errors.Is(err, fs.ErrNotExist) {
		return fd, err
	}
	if !d.isCurrent(g, f.Ino) {
		return nil, errSwitched
	}
	fd, created, err := d.openForWrite(p, diskio.Background)
	if err != nil || !created {
		return fd, err
	}
	if err := d.c.ev.dropRecords(g, f.Ino); err != nil {
		fd.Close()
		return nil, err
	}
	return fd, nil
}

func (d *downloads) record(g *gen, f File, fl *fetch) error {
	if err := diskio.DataSync(fl.fd, diskio.Background); err != nil {
		return fmt.Errorf("sync %s: %w", f.ID, err)
	}

	defer d.c.act(false, actionqueue.Download, f.Ino).Done()
	if !d.isCurrent(g, f.Ino) {
		return errSwitched
	}
	same, err := samePath(fl.fd, d.c.path(f.ID))
	if err != nil {
		return err
	}
	if !same {
		return errReplaced
	}
	g.recMu.Lock()
	defer g.recMu.Unlock()
	if !g.synced {
		if err := diskio.SyncDir(filepath.Dir(d.c.path(f.ID)), diskio.Background); err != nil {
			return err
		}
		g.synced = true
	}
	if err := d.c.opt.Records.AddPiece(f.Ino, fl.Off, fl.Len()); err != nil {
		return err
	}
	d.c.mu.Lock()
	g.pieces.Add(fl.Span)
	d.c.room.Worths().Came(f.Ino, fl.Off, fl.End, fl.reads)
	g.drop(fl)
	d.noteFetching(g)
	fl.recorded = true
	join := len(g.pieces) > g.joinAt
	d.c.ck.startCheck(g, f)

	extra := g.extentPageReserved
	g.extentPageReserved = true
	d.c.mu.Unlock()
	if extra {
		d.c.room.Release(sparse.Page())
	}
	if join {
		d.join(g, f)
	}
	return nil
}

func samePath(fd *os.File, path string) (bool, error) {
	var a, b unix.Stat_t
	if err := unix.Fstat(int(fd.Fd()), &a); err != nil {
		return false, err
	}
	err := unix.Stat(path, &b)
	if errors.Is(err, syscall.ENOENT) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return a.Dev == b.Dev && a.Ino == b.Ino, nil
}

func (d *downloads) join(g *gen, f File) {
	d.c.mu.Lock()
	before := len(g.pieces)
	joined := g.pieces.Joined()
	d.c.mu.Unlock()
	g.joinAt = max(joinAbove, 2*len(joined))
	if len(joined) == before {
		return
	}
	rec := make([]stored.Piece, len(joined))
	for i, s := range joined {
		rec[i] = stored.Piece{Off: s.Off, Len: s.Len()}
	}
	if err := d.c.opt.Records.ReplacePieces(f.Ino, rec); err != nil {
		d.c.log.Warn("join cached pieces", "id", f.ID, "err", err)
		return
	}
	d.c.mu.Lock()
	g.pieces = joined
	d.c.room.Worths().Joined(f.Ino, rec)
	d.c.mu.Unlock()
	d.c.log.Warn("a file holds many cached pieces; its touching pieces are joined",
		"id", f.ID, "pieces", before, "joined", len(joined))
}
