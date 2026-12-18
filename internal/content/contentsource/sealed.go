package contentsource

import (
	"context"
	"errors"
	"fmt"
	"io"
)

const sealBlock = 1 << 20

const openBlock = 256 << 10

var errNoKey = errors.New("the file is sealed in Drive, and the daemon has no key to open it")

type sealed struct {
	id, rev string
	size    int64
	exact   bool
}

func (s *Source) raw(ctx context.Context, f sealed, off, n int64, sink func([]byte) error) error {
	if f.exact {
		return s.opt.Drive.StreamRevision(ctx, f.id, f.rev, off, n, sink)
	}
	return s.downloadOpen(ctx, f.id, f.rev, off, n, sink)
}

func (s *Source) downloadSealed(ctx context.Context, f sealed, off, length int64, sink func([]byte) error) error {
	key, err := s.opt.Seals.Key()
	if err != nil {
		s.noteNoKey(f.id)
		return fmt.Errorf("%w: %w", errNoKey, err)
	}
	ra := &sealReader{ctx: ctx, s: s, f: f}
	open, openSize, err := key.Open(ra, f.size)
	if err != nil {
		return err
	}
	end := min(off+length, openSize)
	buf := make([]byte, openBlock)
	for at := off; at < end; {
		n, err := open.ReadAt(buf[:min(int64(len(buf)), end-at)], at)
		if n > 0 {
			if serr := sink(buf[:n]); serr != nil {
				return serr
			}
			at += int64(n)
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if n == 0 {
			return io.ErrUnexpectedEOF
		}
	}
	return nil
}

type sealReader struct {
	ctx context.Context
	s   *Source
	f   sealed

	at    int64
	block []byte
}

func (r *sealReader) ReadAt(p []byte, off int64) (int, error) {
	if off >= r.f.size {
		return 0, io.EOF
	}
	done := 0
	for done < len(p) && off+int64(done) < r.f.size {
		pos := off + int64(done)
		if pos < r.at || pos >= r.at+int64(len(r.block)) {
			if err := r.fill(pos, int64(len(p)-done)); err != nil {
				return done, err
			}
		}
		done += copy(p[done:], r.block[pos-r.at:])
	}
	if done < len(p) {
		return done, io.EOF
	}
	return done, nil
}

func (r *sealReader) fill(pos, want int64) error {
	n := min(max(want, sealBlock), r.f.size-pos)
	block := make([]byte, 0, n)
	err := r.s.raw(r.ctx, r.f, pos, n, func(b []byte) error {
		block = append(block, b...)
		return nil
	})
	if err != nil {
		return err
	}
	if int64(len(block)) != n {
		return io.ErrUnexpectedEOF
	}
	r.at, r.block = pos, block
	return nil
}

func (s *Source) noteNoKey(id string) {
	if err := s.opt.Seals.NoteNoKey(s.opt.Clock.Now(), id); err != nil {
		s.opt.Log.Warn("keep the read of a sealed file without the key", "err", err)
	}
}
