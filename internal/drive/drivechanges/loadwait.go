package drivechanges

import (
	"context"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func LoadTree(ctx context.Context, f *Changes, least time.Duration) error {
	return driveerrors.UntilBack(ctx, least, f.clock.After, func(tries int, pause time.Duration, err error) {
		f.log.Warn("the first read of Drive waits for the network", "try", tries, "wait", pause, "err", err)
	}, func() error { return f.InitialLoad(ctx) })
}
