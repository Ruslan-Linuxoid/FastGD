package driveapi

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

const (
	retryFirst = 200 * time.Millisecond
	retryMax   = 5 * time.Second

	bgRetryMax = 2 * time.Minute
)

func InBackground(ctx context.Context) context.Context { return drivelink.InBackground(ctx) }

func Promptly(ctx context.Context) context.Context { return drivelink.Promptly(ctx) }

type deferringKey struct{}

func Deferring(ctx context.Context) context.Context {
	return context.WithValue(ctx, deferringKey{}, true)
}

type onRetryKey struct{}

func OnRetry(ctx context.Context, fn func(err error, wait time.Duration)) context.Context {
	return context.WithValue(ctx, onRetryKey{}, fn)
}

func (c *transport) do(ctx context.Context, price cost, call func() error) error {
	r, within, cancel := c.newRetryRun(ctx)
	defer cancel()
	for {
		s, err := c.turn(within, price)
		if err != nil {
			return paced(ctx, err)
		}
		v, after, err := driveerrors.Judge(ctx, call(), price.upload)
		c.spent(s, v, price)
		if ended, err2 := r.settles(v, after, err); ended {
			return err2
		}

		next := max(after, r.wait/2+rand.N(r.wait/2+1))
		if r.givesUp(v, after, next) {
			return retryLater(after, err)
		}
		if tell, ok := ctx.Value(onRetryKey{}).(func(error, time.Duration)); ok {
			tell(err, next)
		}
		if err := sleep(ctx, r.c.link.Clock(), next); err != nil {
			return err
		}
		r.longest = r.wait == r.top
		r.wait = min(r.wait*2, r.top)
	}
}

type retryRun struct {
	c                     *transport
	start                 time.Time
	background, deferring bool
	wasOffline            bool
	top, wait             time.Duration

	longest bool
}

func (c *transport) newRetryRun(ctx context.Context) (*retryRun, context.Context, context.CancelFunc) {
	start := c.link.Clock().Now()
	within := ctx
	r := &retryRun{c: c, start: start, top: bgRetryMax, wait: retryFirst}
	r.background = drivelink.Background(ctx)
	r.deferring, _ = ctx.Value(deferringKey{}).(bool)
	cancel := func() {}
	if !r.background {
		within, cancel = context.WithDeadline(ctx, start.Add(c.link.Limits().RetryFor))
		r.top = retryMax
	}
	r.wasOffline = c.link.Offline()
	return r, within, cancel
}

func (r *retryRun) settles(v driveerrors.Verdict, after time.Duration, err error) (bool, error) {
	switch {
	case v == driveerrors.Passed:
		return true, nil
	case v == driveerrors.Refused || v == driveerrors.Unknown:
		return true, err
	case v == driveerrors.Offline && r.wasOffline:
		return true, err
	case r.deferring && v.Busy():
		return true, retryLater(after, err)
	}
	return false, nil
}

func (r *retryRun) givesUp(v driveerrors.Verdict, after, next time.Duration) bool {
	if r.background && v != driveerrors.Offline {
		return r.longest || after > r.top
	}
	return r.c.link.Clock().Since(r.start)+next > r.c.link.Limits().RetryFor
}

func retryLater(after time.Duration, err error) error {
	if after > 0 {
		return &driveerrors.RetryLaterError{After: after, Err: err}
	}
	return err
}

func paced(ctx context.Context, err error) error {
	if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		return driveerrors.ErrPaced
	}
	return err
}

func (c *transport) once(ctx context.Context, price cost, call func() error) error {
	s, err := c.turn(ctx, price)
	if err != nil {
		return err
	}
	v, _, err := driveerrors.Judge(ctx, call(), price.upload)
	c.spent(s, v, price)
	return err
}

func (c *transport) turn(ctx context.Context, price cost) (*drivelink.Spend, error) {
	if price.write && c.readOnly {
		return nil, driveerrors.ErrReadOnly
	}
	return c.link.Turn(ctx, price.units, price.write)
}

func (c *transport) spent(s *drivelink.Spend, v driveerrors.Verdict, price cost) {
	if v != driveerrors.Offline {
		c.units.Add(int64(price.units))
	}
	c.link.Spent(s, v, price.write)
}

func get[T any](ctx context.Context, c *transport, price cost, call func() (T, error)) (T, error) {
	var out T
	err := c.do(ctx, price, func() (err error) {
		out, err = call()
		return err
	})
	return out, err
}

func sleep(ctx context.Context, clk clock.Clock, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := clk.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
