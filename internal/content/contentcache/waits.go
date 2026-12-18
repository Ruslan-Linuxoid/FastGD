package contentcache

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type fetch struct {
	sparse.Span

	prefetch bool
	cancel   context.CancelFunc

	wanted     chan struct{}
	wantedOnce sync.Once

	mu sync.Mutex
	fd *os.File

	arrived int64

	tick  chan struct{}
	ended bool
	err   error

	refs int

	reserved atomic.Int64
	failed   *failedFetch

	recorded bool

	reads int64
}

func (fl *fetch) isWanted() bool {
	select {
	case <-fl.wanted:
		return true
	default:
		return false
	}
}

func (fl *fetch) hold() {
	fl.mu.Lock()
	fl.refs++
	fl.mu.Unlock()
}

func (fl *fetch) release() {
	fl.mu.Lock()
	fl.refs--
	var fd *os.File
	var failed *failedFetch
	if fl.refs == 0 {
		fd, fl.fd = fl.fd, nil
		failed, fl.failed = fl.failed, nil
	}
	fl.mu.Unlock()
	if fd != nil {
		fd.Close()
	}
	if failed != nil {
		failed.c.dl.dropLater(failed.g, failed.f, fl)
	}
}

func (fl *fetch) setFD(fd *os.File) {
	fl.mu.Lock()
	fl.fd = fd
	fl.mu.Unlock()
}

func (fl *fetch) progress(n int64) {
	fl.mu.Lock()
	fl.arrived += n
	close(fl.tick)
	fl.tick = make(chan struct{})
	fl.mu.Unlock()
}

func (fl *fetch) finish(err error) {
	fl.mu.Lock()
	fl.ended, fl.err = true, err
	close(fl.tick)
	fl.mu.Unlock()
}

func (fl *fetch) wait(ctx context.Context, upTo int64) error {
	fl.wantedOnce.Do(func() { close(fl.wanted) })
	for {
		fl.mu.Lock()
		if fl.Off+fl.arrived >= upTo {
			fl.mu.Unlock()
			return nil
		}
		if fl.ended {
			err := fl.err
			fl.mu.Unlock()
			return err
		}
		tick := fl.tick
		fl.mu.Unlock()
		select {
		case <-tick:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (fl *fetch) waitEnd() error {
	for {
		fl.mu.Lock()
		ended, err, tick := fl.ended, fl.err, fl.tick
		fl.mu.Unlock()
		if ended {
			return err
		}
		<-tick
	}
}

func (fl *fetch) arrivedSpan() sparse.Span {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	return sparse.Span{Off: fl.Off, End: fl.Off + fl.arrived}
}

func (fl *fetch) readAt(p []byte, off int64) error {
	fl.mu.Lock()
	fd := fl.fd
	fl.mu.Unlock()
	if _, err := fd.ReadAt(p, off); err != nil {
		return fmt.Errorf("read at %d: %w", off, err)
	}
	return nil
}

func (d *downloads) readClaimed(
	ctx context.Context, g *gen, f File, p []byte, off, end int64, in *atomic.Int64, waits []*fetch,
) (bool, error) {
	if err := d.waitFetches(ctx, g, waits, end); err != nil {
		return false, err
	}

	defer d.c.act(true, actionqueue.Read, f.Ino).Done()
	rd := &claimedRead{f: f, p: p, off: off, end: end, in: in}
	if stale := d.snapshot(g, rd, waits); stale {
		return false, errSwitched
	}
	for pos := off; pos < end; {
		var to int64
		var ok bool
		var err error
		if fl := fetchAt(waits, pos); fl != nil {
			to, ok, err = d.readFetched(rd, fl, pos)
		} else {
			to, ok, err = d.readRecorded(rd, pos)
		}
		if err != nil || !ok {
			return false, err
		}
		pos = to
	}
	return true, nil
}

type claimedRead struct {
	f        File
	p        []byte
	off, end int64
	in       *atomic.Int64

	recorded sparse.Spans

	wasRecorded map[*fetch]bool
}

func (d *downloads) waitFetches(ctx context.Context, g *gen, waits []*fetch, end int64) error {
	for _, fl := range waits {
		if fl.Off >= end {
			continue
		}
		if err := fl.wait(ctx, min(fl.End, end)); err != nil {

			return d.stopped(g, err, errSwitched)
		}
	}
	return nil
}

func (d *downloads) snapshot(g *gen, rd *claimedRead, waits []*fetch) (stale bool) {
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	rd.recorded = slices.Clone(g.pieces)
	rd.wasRecorded = map[*fetch]bool{}
	for _, fl := range waits {
		rd.wasRecorded[fl] = fl.recorded
	}
	return g.stale
}

func (d *downloads) readFetched(rd *claimedRead, fl *fetch, pos int64) (to int64, ok bool, err error) {
	to = min(fl.End, rd.end)
	if rd.wasRecorded[fl] && !rd.recorded.Covers(sparse.Span{Off: pos, End: to}) {

		return 0, false, nil
	}
	if err := fl.readAt(rd.p[pos-rd.off:to-rd.off], pos); err != nil {
		return 0, false, fmt.Errorf("%s: %w", rd.f.ID, err)
	}

	if rd.in.Swap(fl.Off) != fl.Off {
		d.c.mu.Lock()
		late := fl.recorded
		if !late {
			fl.reads++
		}
		d.c.mu.Unlock()
		if late {
			d.c.room.Worths().Hit(rd.f.Ino, fl.Off)
		}
	}
	return to, true, nil
}

func (d *downloads) readRecorded(rd *claimedRead, pos int64) (to int64, ok bool, err error) {
	s, ok := rd.recorded.At(pos)
	if !ok {
		return 0, false, nil
	}
	to = min(s.End, rd.end)
	if err := d.readSparse(rd.f.ID, rd.p[pos-rd.off:to-rd.off], pos); err != nil {
		return 0, false, err
	}
	if rd.in.Swap(s.Off) != s.Off {
		d.c.room.Worths().Hit(rd.f.Ino, s.Off)
	}
	return to, true, nil
}

func fetchAt(fs []*fetch, pos int64) *fetch {
	for _, fl := range fs {
		if fl.Off <= pos && pos < fl.End {
			return fl
		}
	}
	return nil
}
