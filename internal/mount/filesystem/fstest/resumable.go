//go:build testhooks

package fstest

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

type UploadRequests struct {
	Sessions, Status, Simple int
	Chunks                   []int64
	Sizes                    []int64
}

func UploadsSeen(t *testing.T, env *testenv.Env) UploadRequests {
	t.Helper()
	var u UploadRequests
	for _, r := range env.Emu.Requests() {
		if !strings.HasPrefix(r.Path, "/upload/") {
			continue
		}
		switch {
		case r.Method == http.MethodPut && strings.HasPrefix(r.ContentRange, "bytes */"):
			u.Status++
		case r.Method == http.MethodPut:
			var from, to, size int64
			if _, err := fmt.Sscanf(r.ContentRange, "bytes %d-%d/%d", &from, &to, &size); err != nil {
				t.Fatalf("chunk with Content-Range %q", r.ContentRange)
			}
			u.Chunks = append(u.Chunks, from)
			u.Sizes = append(u.Sizes, to-from+1)
		case r.Query.Get("uploadType") == "resumable":
			u.Sessions++
		default:
			u.Simple++
		}
	}
	return u
}

func ChunksUpTo(t *testing.T, env *testenv.Env, held int64) []int64 {
	t.Helper()
	env.Clock.Advance(20 * time.Minute)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		env.FS.SyncOnce(ctx)
		close(done)
	}()
	testenv.WaitUntil(t, func() bool { return env.Emu.SessionBytes() >= held })
	stop()
	<-done
	return UploadsSeen(t, env).Sizes
}
