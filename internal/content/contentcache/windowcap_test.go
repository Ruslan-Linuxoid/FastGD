package contentcache

import (
	"context"
	"log/slog"
	"net/http/httptrace"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestWindowCapAddsTheLatency(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const (
			mib     = 1 << 20
			size    = 2 * mib
			chunk   = 64 << 10
			rate    = 6 * mib
			latency = 500 * time.Millisecond
		)
		c, err := New(Options{Queue: actionqueue.New(),
			Dir: t.TempDir(), Records: newMemRecords(stored.Item{Ino: 2, ID: "f", Size: size}), Size: 1 << 30,
			Share: 1.0 / 8, TransferTime: 500 * time.Millisecond,
			Source: downloadFunc(func(ctx context.Context, _, _ string, _, n int64, sink func([]byte) error) error {
				trace := httptrace.ContextClientTrace(ctx)
				trace.WroteRequest(httptrace.WroteRequestInfo{})
				time.Sleep(latency)
				trace.GotFirstResponseByte()
				for sent := int64(0); sent < n; sent += chunk {
					time.Sleep(time.Second * chunk / rate)
					if err := sink(make([]byte, min(chunk, n-sent))); err != nil {
						return err
					}
				}
				return nil
			}),
			Log: slog.New(slog.DiscardHandler),
		})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		f := File{Ino: 2, ID: "f", Size: size, Base: size}
		r, err := c.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		c.dl.prefetch(r.g, f, sparse.Span{Off: 0, End: size})
		time.Sleep(time.Minute)
		synctest.Wait()
		if got := c.WindowCap(); got != 4*mib {
			t.Fatalf("at 6 MiB/s and a latency of 500 ms the cap is %d, want 4 MiB", got)
		}
	})
}
