package roothelper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

const AskWait = time.Minute

type helperConn interface {
	io.ReadWriteCloser
	SetDeadline(t time.Time) error
}

func (h *Helper) ask(req request) error {
	_, err := h.askFor(req)
	return err
}

func (h *Helper) askFor(req request) (reply, error) { return h.askIn(context.Background(), req) }

func (h *Helper) askIn(ctx context.Context, req request) (reply, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lost != nil {
		return reply{}, h.lost
	}

	var deadline sync.Mutex
	cut, cutDone := false, make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(cutDone)
		deadline.Lock()
		defer deadline.Unlock()
		cut = true
		_ = h.conn.SetDeadline(time.Unix(1, 0))
	})
	renew := func() {
		deadline.Lock()
		defer deadline.Unlock()
		if !cut && h.wait > 0 {

			_ = h.conn.SetDeadline(clock.Real{}.Now().Add(h.wait))
		}
	}
	rep, err := h.exchange(req, renew)
	if !stop() {
		<-cutDone
	}
	switch {
	case cut && err != nil:
		h.lost = fmt.Errorf("the helper: %w", ctx.Err())
	case errors.Is(err, os.ErrDeadlineExceeded):
		h.lost = fmt.Errorf("%w in %v: %w", errNoAnswer, h.wait, err)
	}
	if h.lost != nil {
		return reply{}, h.lost
	}

	_ = h.conn.SetDeadline(time.Time{})
	return rep, err
}

var errNoAnswer = errors.New("the helper did not answer")

func (h *Helper) exchange(req request, renew func()) (reply, error) {
	renew()
	if err := h.enc.Encode(req); err != nil {
		return reply{}, fmt.Errorf("the helper: %w", err)
	}
	for {
		renew()
		var rep reply
		if err := h.dec.Decode(&rep); err != nil {
			return reply{}, fmt.Errorf("the helper: %w", err)
		}
		if rep.Going {
			continue
		}
		if rep.Error != "" {
			return rep, Refusal(rep.Error, rep.Code)
		}
		return rep, nil
	}
}
