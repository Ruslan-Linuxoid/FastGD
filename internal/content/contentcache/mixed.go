package contentcache

import (
	"context"

	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

var ErrMixed = errors.New("the cached content of the file is of another version")

type check struct {
	md5  string
	done chan struct{}
	err  error
}

func (ch *check) over() bool {
	select {
	case <-ch.done:
		return true
	default:
		return false
	}
}

func (k *checks) startCheck(g *gen, f File) *check {
	if ch := g.check; ch != nil && (!ch.over() || ch.md5 == f.MD5 && ch.lasts()) {
		return ch
	}
	if k.c.closed {
		ch := &check{md5: f.MD5, done: make(chan struct{}), err: errClosed}
		close(ch.done)
		return ch
	}
	if !checkable(g, f) {
		return nil
	}
	ch := &check{md5: f.MD5, done: make(chan struct{})}
	g.check = ch
	k.c.dl.wg.Go(func() { k.finishCheck(g, f, ch) })
	return ch
}

func (ch *check) lasts() bool {
	return ch.err == nil || errors.Is(ch.err, ErrMixed) || errors.Is(ch.err, ErrStale)
}

func checkable(g *gen, f File) bool {
	return f.MD5 != "" && f.Size != 0 && f.Base == f.Size && !g.local && !g.stale &&
		g.pieces.Covers(sparse.Span{Off: 0, End: f.Size})
}

func (k *checks) finishCheck(g *gen, f File, ch *check) {
	t := k.c.act(false, actionqueue.Check, f.Ino)
	mixed := false
	if it, err := k.c.opt.Records.ByID(f.ID); err != nil || it.ContentMD5() != f.MD5 || it.Size != f.Size {

		ch.err = ErrStale
		if err != nil && !errors.Is(err, database.ErrNotFound) {
			k.c.log.Warn("look up the file of a check", "id", f.ID, "err", err)
		}
	} else {
		mixed = k.runCheck(g, f, ch)
	}
	if fn := k.beforeDone.Load(); fn != nil {
		(*fn)(f.Ino)
	}
	t.Done()
	close(ch.done)
	if errors.Is(ch.err, fs.ErrNotExist) {

		k.c.log.Warn("cached file is gone, fetching it again", "id", f.ID)
		if err := k.c.ev.forget(g, f.Ino); err != nil {
			k.c.log.Warn("forget the pieces of a file gone", "id", f.ID, "err", err)
		}
	}

	if mixed {
		k.add(f)
	}
}

func (k *checks) add(f File) {
	k.c.mu.Lock()
	k.mixed = append(k.mixed, f)
	k.c.mu.Unlock()
	select {
	case k.heard <- struct{}{}:
	default:
	}
}

func (c *Cache) NextMixed() (ctx context.Context, f File, done func(), ok bool) {
	for {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return nil, File{}, nil, false
		}
		if k := c.ck; len(k.mixed) > 0 {
			f, k.mixed = k.mixed[0], k.mixed[1:]
			c.dl.wg.Add(1)
			c.mu.Unlock()
			return c.dl.bg, f, c.dl.wg.Done, true
		}
		c.mu.Unlock()
		select {
		case <-c.ck.heard:
		case <-c.dl.bg.Done():
		}
	}
}

func (k *checks) runCheck(g *gen, f File, ch *check) bool {
	sum, err := k.sum(f)
	k.c.mu.Lock()
	current, whole := k.c.gens[f.Ino] == g, checkable(g, f)
	k.c.mu.Unlock()
	if !current {

		ch.err = ErrStale
	}
	if !current || !whole {

		return false
	}
	if err != nil {
		ch.err = err
		if k.c.dl.bg.Err() == nil {
			k.c.log.Warn("check the cached content of a file", "id", f.ID, "err", err)
		}
		return false
	}
	if sum == f.MD5 {
		return false
	}
	k.c.log.Warn("the cached content of a file is of another version than its md5 tells",
		"id", f.ID, "md5", f.MD5, "cached", sum)
	ch.err = ErrMixed
	return true
}

const sumBuf = 1 << 20

func (k *checks) sum(f File) (string, error) {
	fd, err := os.Open(k.c.path(f.ID))
	if err != nil {
		return "", err
	}
	defer fd.Close()

	h := md5.New()
	buf := make([]byte, sumBuf)
	for left := f.Size; left > 0; {
		if err := k.c.dl.bg.Err(); err != nil {
			return "", err
		}
		n, err := io.ReadFull(fd, buf[:min(int64(len(buf)), left)])
		if err != nil {
			return "", fmt.Errorf("%s: %w", f.ID, err)
		}
		h.Write(buf[:n])
		left -= int64(n)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (c *Cache) Check(ctx context.Context, f File) error {
	g, err := c.dl.current(f.Ino)
	if err != nil {
		return err
	}
	if f.Gen != 0 && f.Gen != g.num {
		return ErrStale
	}
	c.mu.Lock()
	ch := c.ck.startCheck(g, f)
	c.mu.Unlock()
	if ch == nil {
		return nil
	}
	if ch.md5 != f.MD5 {

		return ErrStale
	}
	select {
	case <-ch.done:
		return ch.err
	case <-ctx.Done():
		return ctx.Err()
	}
}
