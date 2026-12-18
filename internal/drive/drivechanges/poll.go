package drivechanges

import (
	"cmp"
	"context"
	"strconv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

const pollInterval = 10 * time.Second

func (o Options) pollEvery() time.Duration { return cmp.Or(o.PollEvery, pollInterval) }

const tickSlack = 10 * time.Millisecond

func (f *Changes) PollDrive(ctx context.Context) {
	seconds := f.clock.NewTicker(time.Second)
	defer seconds.Stop()
	poll := func() {
		if err := f.PollChanges(ctx); Tells(ctx, err) {
			f.log.Warn("poll changes", "err", err)
		}
	}
	polled := f.clock.Now()
	poll()
	for {
		select {
		case <-ctx.Done():
			return
		case <-seconds.C():

			now := f.clock.Now()
			if polled.After(now) {

				polled = now
			}
			if now.Sub(polled) >= f.pollEvery-tickSlack {
				if polled = polled.Add(f.pollEvery); now.Sub(polled) >= time.Second {
					polled = now
				}
				poll()
				if end := f.clock.Now(); end.Sub(polled) >= f.pollEvery {
					polled = end
				}
			}
		}
	}
}

func (f *Changes) WatchQuota(ctx context.Context) {
	seconds := f.clock.NewTicker(time.Second)
	defer seconds.Stop()
	quotas := f.clock.NewTicker(quota.Interval)
	defer quotas.Stop()
	probes := f.clock.NewTicker(quota.ProbeInterval)
	defer probes.Stop()
	read := func() {
		f.limits.SetStale(false)
		if err := f.RefreshQuota(ctx); Tells(ctx, err) {
			f.log.Warn("read the Drive quota", "err", err)
		}
	}
	read()
	for {
		select {
		case <-ctx.Done():
			return
		case <-seconds.C():
			if f.limits.Stale() {
				read()
			}
		case <-quotas.C():
			read()
		case <-probes.C():

			if f.drive.Offline() {
				_ = f.RefreshQuota(ctx)
			}
		}
	}
}

const lastPollSaved = time.Minute

func (f *Changes) notePoll() {
	f.seals.Polled()
	now := f.clock.Now()
	saved := f.pollSaved.Load()
	if now.Sub(time.Unix(0, saved)) < lastPollSaved || !f.pollSaved.CompareAndSwap(saved, now.UnixNano()) {
		return
	}
	if err := f.store.SetState(statekeys.LastPoll, strconv.FormatInt(stamps.Nanos(now), 10)); err != nil {
		f.pollSaved.CompareAndSwap(now.UnixNano(), saved)
		f.log.Warn("write the time of the last poll of Drive", "err", err)
	}
}

func Tells(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() == nil && !driveerrors.IsLoginExpired(err)
}

func (f *Changes) RefreshQuota(ctx context.Context) error {
	a, err := f.drive.Account(ctx)
	if err != nil {
		return err
	}

	if err := f.limits.Keep(a.Quota); err != nil {
		return err
	}
	f.cache.SetDriveFiles(a.Quota.Files())
	email, _, err := f.store.GetState(statekeys.Email)
	if err != nil {
		f.log.Warn("read the account's email", "err", err)
	}
	if a.Email != "" && a.Email != email {
		return f.store.SetState(statekeys.Email, a.Email)
	}
	return nil
}
