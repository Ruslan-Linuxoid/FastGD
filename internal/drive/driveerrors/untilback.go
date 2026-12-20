package driveerrors

import (
	"cmp"
	"context"
	"time"
)

const (
	backLeast = 5 * time.Second
	backMost  = 2 * time.Minute
)

func UntilBack(ctx context.Context, least time.Duration, after func(time.Duration) <-chan time.Time,
	waits func(tries int, pause time.Duration, err error), try func() error,
) error {
	least = cmp.Or(least, backLeast)
	for tries := 1; ; tries++ {
		err := try()
		if err == nil || !IsNetwork(err) || ctx.Err() != nil {
			return err
		}
		pause := Backoff(tries, least, backMost)
		waits(tries, pause, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-after(pause):
		}
	}
}
