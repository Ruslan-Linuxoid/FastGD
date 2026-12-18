package driveapi_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math/rand/v2"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
)

const (
	kib = 1 << 10
	mib = 1 << 20
)

func inBubble(t *testing.T, o driveapi.Options, test func(t *testing.T, emu *driveemulator.Emulator,
	cl *driveapi.Client)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		emu := driveemulator.New()
		o.BaseURL, o.HTTPClient = "http://emulator", &http.Client{Transport: inprocess.Transport(emu)}
		cl, err := driveapi.New(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		test(t, emu, cl)
	})
}

func randomBytes(n int, seed uint64) []byte {
	var key [32]byte
	binary.LittleEndian.PutUint64(key[:], seed)
	b := make([]byte, n)
	_, _ = rand.NewChaCha8(key).Read(b)
	return b
}

func capped(total, bytesPerSecond int64) time.Duration {
	return time.Duration(float64(total-64<<10) / float64(bytesPerSecond) * float64(time.Second))
}

func requireTook(t *testing.T, what string, took, want time.Duration) {
	t.Helper()
	if d := took - want; d < -20*time.Millisecond || d > 20*time.Millisecond {
		t.Fatalf("%s took %v, want %v", what, took, want)
	}
}

func TestDownloadsTogetherGoAtTheCap(t *testing.T) {
	const speed = 4 << 20
	inBubble(t, driveapi.Options{Speed: driveapi.Speed{Download: speed}}, func(t *testing.T, emu *driveemulator.Emulator,
		cl *driveapi.Client) {
		ctx := context.Background()
		sink := func([]byte) error { return nil }
		ids := make([]string, 0, 4)
		for i := range 4 {
			ids = append(ids, emu.WriteFile(emu.Root(), string(rune('a'+i)), randomBytes(mib, uint64(300+i))))
		}

		start := time.Now()
		var wg sync.WaitGroup
		for _, id := range ids {
			wg.Go(func() {
				if err := cl.Stream(ctx, id, 0, mib, sink); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		requireTook(t, "4 MiB of downloads at 4 MiB/s", time.Since(start), capped(4*mib, speed))
	})
}

func TestUploadsTogetherGoAtTheCap(t *testing.T) {
	const speed = 4 << 20
	inBubble(t, driveapi.Options{Speed: driveapi.Speed{Upload: speed}}, func(t *testing.T, emu *driveemulator.Emulator,
		cl *driveapi.Client) {
		ctx := context.Background()
		ids, err := cl.GenerateIDs(ctx, 4)
		if err != nil {
			t.Fatal(err)
		}
		content := randomBytes(mib, 304)
		body := func() io.Reader { return bytes.NewReader(content) }

		if _, err := driveupload.New(cl).CreateFile(ctx, ids[2], "old.bin", emu.Root(), "application/octet-stream",
			time.Now(), 0,
			func() io.Reader { return bytes.NewReader(nil) }); err != nil {
			t.Fatal(err)
		}
		session, err := driveupload.New(cl).StartCreate(ctx, ids[3], "session.bin", emu.Root(),
			"application/octet-stream", time.Now(), mib)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		var wg sync.WaitGroup
		for _, send := range []func() error{
			func() error {
				_, err := driveupload.New(cl).CreateFile(ctx, ids[0], "a.bin", emu.Root(),
					"application/octet-stream", time.Now(), mib, body)
				return err
			},
			func() error {
				_, err := driveupload.New(cl).CreateFile(ctx, ids[1], "b.bin", emu.Root(),
					"application/octet-stream", time.Now(), mib, body)
				return err
			},
			func() error {
				_, err := driveupload.New(cl).UpdateContent(ctx, ids[2], "application/octet-stream", time.Now(), mib, body)
				return err
			},
			func() error {
				_, err := driveupload.New(cl).SendChunk(ctx, session, 0, mib, mib, body())
				return err
			},
		} {
			wg.Go(func() {
				if err := send(); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		requireTook(t, "4 MiB of uploads at 4 MiB/s", time.Since(start), capped(4*mib, speed))
		for _, id := range ids {
			if f, ok := emu.Get(id); !ok || !bytes.Equal(f.Content, content) {
				t.Fatalf("%s went up different", id)
			}
		}
	})
}

func TestWithoutACapNothingWaits(t *testing.T) {
	inBubble(t, driveapi.Options{}, func(t *testing.T, emu *driveemulator.Emulator, cl *driveapi.Client) {
		id := emu.WriteFile(emu.Root(), "f.bin", randomBytes(4*mib, 305))
		start := time.Now()
		if err := cl.Stream(context.Background(), id, 0, 4*mib, func([]byte) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took != 0 {
			t.Fatalf("a download without a cap waited %v of the bubble's time", took)
		}
	})
}

func TestALowCapIsNotPassedAtTheStart(t *testing.T) {
	const speed = 10 << 10
	inBubble(t, driveapi.Options{Speed: driveapi.Speed{Download: speed}}, func(t *testing.T, emu *driveemulator.Emulator,
		cl *driveapi.Client) {
		id := emu.WriteFile(emu.Root(), "f.bin", randomBytes(100*kib, 308))
		start := time.Now()
		if err := cl.Stream(context.Background(), id, 0, 100*kib, func([]byte) error { return nil }); err != nil {
			t.Fatal(err)
		}

		requireTook(t, "100 KiB at 10 KiB/s", time.Since(start), 9*time.Second)
	})
}
