package driveapi_test

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
)

func TestARequestOnTheLinkWaitsForItsTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		emu := driveemulator.New()
		link := drivelink.New(drivelink.Options{Limits: drivelink.Limits{PerSecond: 1},
			Base: inprocess.Transport(emu)})
		cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator", Link: link})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		for range 2 {
			if _, err := cl.Get(context.Background(), emu.Root()); err != nil {
				t.Fatal(err)
			}
		}
		if took := time.Since(start); took > 1500*time.Millisecond {
			t.Fatalf("two calls at a call a second took %v: a call takes more turns than one", took)
		}
		start = time.Now()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
			"http://emulator/drive/v3/about?fields=user", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := link.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if took := time.Since(start); took < time.Second {
			t.Fatalf("a request on the link went %v after a call, at a call a second", took)
		}
	})
}
