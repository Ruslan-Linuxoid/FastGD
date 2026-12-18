package driveapi_test

import (
	"context"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

const answerSilence = 60 * time.Second

func TestAnUploadDriveAnswersSlowlyGoesOnce(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		release := w.emu.HoldUploads()
		time.AfterFunc(answerSilence/2, release)
		if _, err := w.upload(t, 5); err != nil {
			t.Fatalf("an upload Drive answers in %v failed: %v", answerSilence/2, err)
		}
		if n := w.uploads(); n != 1 {
			t.Errorf("an upload Drive answers in %v went %d times, want once", answerSilence/2, n)
		}
		if w.cl.Offline() {
			t.Error("an upload Drive answers slowly tells the network down")
		}
	})
}

func TestAnUploadDriveKeepsSilentOnGivesUpAfterAMinute(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		release := w.emu.HoldUploads()
		defer release()
		start := time.Now()
		_, err := w.upload(t, 5)
		if took := time.Since(start); took < answerSilence || took > answerSilence+time.Second {
			t.Errorf("an upload Drive keeps silent on gave up after %v, want %v", took, answerSilence)
		}
		if !driveerrors.IsNetwork(err) {
			t.Errorf("an upload Drive keeps silent on fails with %v, want an error of the network", err)
		}
	})
}

func TestADownloadWhoseBodyDoesNotBeginGivesUpAfterAMinute(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		f, err := w.upload(t, 5)
		if err != nil {
			t.Fatal(err)
		}
		w.emu.StallMedia(0)
		start := time.Now()
		err = w.cl.Stream(driveapi.InBackground(context.Background()), f.ID, 0, 5, func([]byte) error { return nil })
		if took := time.Since(start); took < answerSilence || took > answerSilence+time.Second {
			t.Errorf("a download whose body does not begin gave up after %v, want %v", took, answerSilence)
		}
		if !driveerrors.IsNetwork(err) {
			t.Errorf("a download whose body does not begin fails with %v, want an error of the network", err)
		}
	})
}

func TestADownloadAProgramWaitsForWhoseBodyDoesNotBeginGivesUpInTenSeconds(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		f, err := w.upload(t, 5)
		if err != nil {
			t.Fatal(err)
		}
		w.emu.StallMedia(0)
		start := time.Now()
		err = w.cl.Stream(context.Background(), f.ID, 0, 5, func([]byte) error { return nil })
		if took := time.Since(start); took < 10*time.Second || took > 11*time.Second {
			t.Errorf("a download a program waits for gave up after %v, want 10s", took)
		}
		if !driveerrors.IsNetwork(err) {
			t.Errorf("a download a program waits for fails with %v, want an error of the network", err)
		}
	})
}

func TestAnUploadWaitingWhileTheNetworkIsDownGivesUpInThreeSeconds(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		release := w.emu.HoldUploads()
		defer release()
		time.AfterFunc(time.Second, func() {
			w.emu.SetOffline(true)
			_, _ = w.cl.Get(context.Background(), w.emu.Root())
		})
		start := time.Now()
		_, _ = w.upload(t, 5)
		if took := w.firstTryAt.Sub(start); took < 3*time.Second || took > 4*time.Second {
			t.Errorf("an upload waiting while the network is down gave up after %v, want 3s", took)
		}
		if !driveerrors.IsNetwork(w.firstTry) {
			t.Errorf("an upload waiting while the network is down fails with %v, want an error of the network",
				w.firstTry)
		}
	})
}

func TestAnUploadWhoseBodyStopsGivesUpInFiveSeconds(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		w.l.readsUpTo = 64 << 10
		_, _ = w.upload(t, 1<<20)
		w.l.mu.Lock()
		stopped := w.l.stoppedAt
		w.l.mu.Unlock()
		if took := w.firstTryAt.Sub(stopped); stopped.IsZero() || took < 5*time.Second || took > 6*time.Second {
			t.Errorf("an upload whose body stopped gave up %v into the stop, want 5s", took)
		}
		if !driveerrors.IsNetwork(w.firstTry) {
			t.Errorf("an upload whose body stopped fails with %v, want an error of the network", w.firstTry)
		}
	})
}

func TestAConnectionThatDoesNotComeUpGivesUpInTenSeconds(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		w.l.hangs = true
		start := time.Now()
		var first error
		var firstAt time.Time
		ctx := driveapi.OnRetry(driveapi.InBackground(context.Background()), func(err error, _ time.Duration) {
			if first == nil {
				first, firstAt = err, time.Now()
			}
		})
		_, _ = w.cl.Get(ctx, w.emu.Root())
		if took := firstAt.Sub(start); first == nil || took < 10*time.Second || took > 11*time.Second {
			t.Errorf("a connection that does not come up was given up after %v, want 10s", took)
		}
		if !driveerrors.IsNetwork(first) {
			t.Errorf("a connection that does not come up fails with %v, want an error of the network", first)
		}
	})
}

func TestAConnectionBrokenAmidAnUploadTellsTheNetworkDown(t *testing.T) {
	t.Parallel()
	onTheWire(t, func(t *testing.T, w *wire) {
		release := w.emu.HoldUploads()
		defer release()
		go func() { _, _ = w.upload(t, 5) }()
		time.Sleep(time.Second)
		w.l.cut()
		time.Sleep(10 * time.Millisecond)
		if !w.cl.Offline() {
			t.Error("a connection broken amid an upload does not tell the network down")
		}
		w.emu.SetOffline(true)
	})
}
