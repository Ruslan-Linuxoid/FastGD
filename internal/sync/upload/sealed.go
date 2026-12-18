package upload

import (
	"fmt"
	"io"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

const Sealing = "sealing"

type sealed struct {
	bytes []byte
	sum   localcontent.Sum
}

func (f *transfer) seal(st *editstate.State, snap snapshot) (sealed, error) {
	from := tailFrom(snap.size)
	last := make([]byte, snap.size-from)
	h := localcontent.NewSummer()
	_, err := io.Copy(h, io.NewSectionReader(snap.fd, 0, from))
	if err == nil {
		_, err = snap.fd.ReadAt(last, from)
	}
	if f.o.Chunk != nil {
		_ = f.o.Chunk(Sealing)
	}

	if st.Outdated(snap.gen) {
		return sealed{}, errOutdated
	}
	if err != nil {
		return sealed{}, fmt.Errorf("read the local content: %w", err)
	}
	_, _ = h.Write(last)
	return sealed{bytes: last, sum: h.Sum()}, nil
}

type sealedBody struct {
	st   *editstate.State
	snap snapshot
	off  int64

	tail []byte
	held bool

	sum *localcontent.Summer

	outdated *atomic.Bool

	seals *encryption.Seals
}

func (b *sealedBody) Read(p []byte) (int, error) {
	if b.outdated.Load() {
		return 0, errOutdated
	}
	from := tailFrom(b.snap.size)
	if b.off < from {
		n, err := b.snap.fd.ReadAt(p[:min(int64(len(p)), from-b.off)], b.off)
		if n == 0 {
			return 0, b.cutShort(err)
		}
		_, _ = b.sum.Write(p[:n])
		b.off += int64(n)
		return n, nil
	}
	if !b.held {
		b.tail = make([]byte, b.snap.size-from)
		_, err := b.snap.fd.ReadAt(b.tail, from)
		if err != nil || b.st.Outdated(b.snap.gen) {
			return 0, b.cutShort(err)
		}
		_, _ = b.sum.Write(b.tail)
		if err := traceSent(b.seals, b.snap, b.sum.Sum().MD5); err != nil {
			return 0, err
		}
		b.held = true
	}
	if b.off == b.snap.size {
		return 0, io.EOF
	}
	n := copy(p, b.tail[b.off-from:])
	b.off += int64(n)
	return n, nil
}

func (b *sealedBody) cutShort(err error) error {
	if b.st.Outdated(b.snap.gen) {
		b.outdated.Store(true)
		return errOutdated
	}
	return fmt.Errorf("read the local content: %v", err)
}
