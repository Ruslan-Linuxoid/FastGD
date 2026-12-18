package localedits

import (
	"context"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func waitFor(wait bool) time.Duration {
	if wait {
		return swapWait
	}
	return 0
}

func again(wait bool, why string) string {
	if wait {
		return ""
	}
	return why
}

func stopped(ctx context.Context, err error) error {
	if ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

func (m *Recorder) take(ctx context.Context, ino stored.Ino) (*actionqueue.Ticket, error) {
	objs := []actionqueue.Object{actionqueue.File(uint64(ino))}
	if t, _, taken := m.opt.Queue.Victim(actionqueue.Conflict, objs); taken {
		return t, nil
	}
	return m.opt.Queue.Acquire(ctx, false, actionqueue.Conflict, objs...)
}
