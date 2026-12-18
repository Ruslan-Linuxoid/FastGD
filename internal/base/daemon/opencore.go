package daemon

import (
	"cmp"
	"context"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"log/slog"
	"time"

	systemd "github.com/coreos/go-systemd/v22/daemon"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

const signInRetry = 10 * time.Second

func openCore(ctx context.Context, opt filesystem.Options, signedIn func(context.Context) error,
	log *slog.Logger,
) (*filesystem.FS, *actionqueue.Queue, error) {
	for {
		store, err := recovery.OpenStore(opt.CacheDir, opt.Clock.Now(), log)
		if err != nil {
			return nil, nil, err
		}
		opt.Queue = actionqueue.New()
		fsys, err := filesystem.Open(ctx, opt, store)
		if err == nil || ctx.Err() != nil || !driveerrors.IsLoginExpired(err) {
			return fsys, opt.Queue, err
		}
		notifySystemd(log, "STATUS=Google refuses the sign-in: run fastgd auth")
		if err := waitSignIn(ctx, opt.Clock, cmp.Or(opt.Tune.PollEvery, signInRetry), signedIn); err != nil {
			return nil, nil, err
		}
		notifySystemd(log, "STATUS=loading the tree from Drive")
	}
}

func waitSignIn(ctx context.Context, clk clock.Clock, every time.Duration,
	signedIn func(context.Context) error,
) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-clk.After(every):
		}
		if err := signedIn(ctx); !driveerrors.IsLoginExpired(err) {
			return nil
		}
	}
}

func notifySystemd(log *slog.Logger, state string) {
	if _, err := systemd.SdNotify(false, state); err != nil {
		log.Warn("notify systemd", "err", err)
	}
}
