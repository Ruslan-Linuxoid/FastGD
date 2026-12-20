package driveapi_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func readsAndWrites(t *testing.T, cl *driveapi.Client, root string, n int) {
	t.Helper()
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if _, err := cl.Get(driveapi.InBackground(context.Background()), root); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if _, err := cl.GenerateIDs(driveapi.InBackground(context.Background()), 1); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func TestTheQuotaOfUnitsHoldsWithTheRate(t *testing.T) {
	inBubble(t, driveapi.Options{Limits: drivelink.Limits{Units: 4000, UnitsWindow: time.Second, RetryFor: time.Minute}},
		func(t *testing.T, emu *driveemulator.Emulator, cl *driveapi.Client) {
			emu.Limits.SetRateQuota(4000, time.Second)
			content := randomBytes(4<<10, 71)
			id := emu.WriteFile(emu.Root(), "f.bin", content)
			emu.ResetRequests()
			var wg sync.WaitGroup
			for range 60 {
				wg.Go(func() {
					sink := func([]byte) error { return nil }
					if err := cl.Stream(context.Background(), id, 0, int64(len(content)), sink); err != nil {
						t.Error(err)
					}
				})
				wg.Go(func() {
					if _, err := cl.Get(context.Background(), id); err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			if n := emu.Limits.RateRefusals(); n != 0 {
				t.Fatalf("Drive refused %d calls by the quota of units", n)
			}
			if r, _ := emu.Limits.RatePeaks(); r > 30 {
				t.Fatalf("Drive got up to %d reads in a second", r)
			}
		})
}

func requireRateHalvesOnARefusalOfAGet(t *testing.T, emu *driveemulator.Emulator, cl *driveapi.Client) {
	t.Helper()
	ctx := driveapi.InBackground(context.Background())
	root := emu.Root()

	emu.Limits.FailRequests(1, 429, "rateLimitExceeded", 0)
	if _, err := cl.Get(ctx, root); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	emu.ResetRequests()
	readsAndWrites(t, cl, root, 60)
	if r, w := emu.Limits.RatePeaks(); r != 15 || w != 30 {
		t.Fatalf("after one refusal of a read Drive got up to %d reads and %d writes in a second, want 15 and 30", r, w)
	}
}

func requireRateOfWritesFallsOnRefusals(t *testing.T, emu *driveemulator.Emulator, cl *driveapi.Client) {
	t.Helper()
	root := emu.Root()

	time.Sleep(time.Minute)
	emu.Limits.FailRequests(1<<20, 403, "userRateLimitExceeded", 0)
	until := time.Now().Add(12 * time.Second)
	lift := time.AfterFunc(12*time.Second, func() { emu.Limits.FailRequests(0, 0, "", 0) })
	t.Cleanup(func() { lift.Stop() })
	var refused sync.WaitGroup
	for range 200 {
		refused.Go(func() {
			for time.Now().Before(until) {
				_, _ = cl.GenerateIDs(context.Background(), 1)
			}
		})
	}
	refused.Wait()
	time.Sleep(2 * time.Second)
	emu.ResetRequests()
	readsAndWrites(t, cl, root, 12)
	if r, w := emu.Limits.RatePeaks(); r != 12 || w < 3 || w > 4 {
		t.Fatalf("after refusals of writes for 12 s Drive got up to %d reads and %d writes in a second, want 12 and 3 or 4",
			r, w)
	}
}

func refuseEveryReadForAMinute(t *testing.T, emu *driveemulator.Emulator, cl *driveapi.Client) {
	t.Helper()
	root := emu.Root()

	emu.Limits.FailRequests(1<<20, 429, "rateLimitExceeded", 0)
	stop := time.Now().Add(time.Minute)
	for time.Now().Before(stop) {
		_, _ = cl.Get(context.Background(), root)
	}
}

func requireRateGrowsBack(t *testing.T, emu *driveemulator.Emulator, cl *driveapi.Client) {
	t.Helper()
	root := emu.Root()
	emu.Limits.FailRequests(0, 0, "", 0)
	emu.ResetRequests()

	var n int
	readAtOnce(cl, root, 11*time.Second, func() { n = len(emu.Requests()) })
	if n < 1 || n > 3 {
		t.Fatalf("at the lowest rate Drive got %d reads in 11 s, want 1 to 3", n)
	}

	time.Sleep(20 * time.Minute)
	emu.ResetRequests()
	var r int
	readAtOnce(cl, root, 3*time.Second, func() { r, _ = emu.Limits.RatePeaks() })
	if r < 15 || r > 22 {
		t.Fatalf("twenty minutes after the refusals Drive gets up to %d reads in a second, want about 20", r)
	}
	time.Sleep(11 * time.Minute)
	emu.ResetRequests()
	readAtOnce(cl, root, 3*time.Second, func() { r, _ = emu.Limits.RatePeaks() })
	if r != 30 {
		t.Fatalf("half an hour after the refusals Drive gets up to %d reads in a second, want 30", r)
	}
}

func readAtOnce(cl *driveapi.Client, root string, d time.Duration, seen func()) {
	ctx, cancel := context.WithCancel(driveapi.InBackground(context.Background()))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for ctx.Err() == nil {
				_, _ = cl.Get(ctx, root)
			}
		})
	}
	time.Sleep(d)
	seen()
	cancel()
	wg.Wait()
}

func TestRateFallsOnRefusals(t *testing.T) {
	t.Parallel()
	inBubble(t, driveapi.Options{Limits: drivelink.DefaultLimits()}, func(t *testing.T, emu *driveemulator.Emulator,
		cl *driveapi.Client) {
		requireRateHalvesOnARefusalOfAGet(t, emu, cl)
		requireRateOfWritesFallsOnRefusals(t, emu, cl)
	})
}

func TestRateFallsToItsLeastAndGrowsBack(t *testing.T) {
	t.Parallel()
	inBubble(t, driveapi.Options{Limits: drivelink.DefaultLimits()}, func(t *testing.T, emu *driveemulator.Emulator,
		cl *driveapi.Client) {
		refuseEveryReadForAMinute(t, emu, cl)
		requireRateGrowsBack(t, emu, cl)
	})
}
