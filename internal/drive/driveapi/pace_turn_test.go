package driveapi_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func TestACallWithNoTurnInTimeFailsAsPaced(t *testing.T) {
	inBubble(t, driveapi.Options{Limits: drivelink.Limits{PerSecond: 0.1, RetryFor: 2 * time.Second}},
		func(t *testing.T, emu *driveemulator.Emulator, cl *driveapi.Client) {
			if _, err := cl.Get(context.Background(), emu.Root()); err != nil {
				t.Fatal(err)
			}
			_, err := cl.Get(context.Background(), emu.Root())
			if !errors.Is(err, driveerrors.ErrPaced) || errors.Is(err, context.DeadlineExceeded) ||
				!driveerrors.IsBusy(err) {
				t.Fatalf("a call with no turn in time fails with %v, want ErrPaced", err)
			}
		})
}
