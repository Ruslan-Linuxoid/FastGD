package driveemulator

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv/pipehttp"
)

func TestTheEndOfASessionSumsAndCopiesNothingUnderMu(t *testing.T) {
	t.Parallel()
	e := New(KeepContentIn(t.TempDir()))
	srv := httptest.NewServer(e)
	defer srv.Close()
	const size = 4 << 20
	content := bytes.Repeat([]byte{7}, size)
	addr := openSession(t, srv, size)
	release := e.HoldUploads()
	sent := make(chan error, 1)
	go func() { sent <- put(t.Context(), addr, fmt.Sprintf("bytes 0-%d/%d", size-1, size), content) }()
	for e.UploadsWaiting() == 0 {
		select {
		case err := <-sent:
			release()
			t.Fatalf("the chunk ended before the end of the session was held: %v", err)
		default:
			runtime.Gosched()
		}
	}
	var held *byte
	e.Items.locked(func() {
		for _, s := range e.sessions {
			held = unsafe.SliceData(s.data)
		}
	})
	release()
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	e.Items.locked(func() {
		if len(e.order) != 1 {
			t.Fatalf("the session stored %d files, want 1", len(e.order))
		}
		f := e.files[e.order[0]]
		if unsafe.SliceData(f.Content) != held {
			t.Error("the end of the session copied its content")
		}
		if e.wholeSums != 0 {
			t.Errorf("the end of the session summed %d contents whole", e.wholeSums)
		}
		if f.md5 != md5Hex(content) {
			t.Errorf("the session stored the md5 %s, want that of its content", f.md5)
		}
	})
}

func openSession(t *testing.T, srv *httptest.Server, size int) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		srv.URL+"/upload/drive/v3/files?uploadType=resumable", strings.NewReader(`{"name":"big.bin"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Upload-Content-Length", strconv.Itoa(size))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Location") == "" {
		t.Fatalf("the session opens with %d at %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	return resp.Header.Get("Location")
}

func put(ctx context.Context, addr, rng string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, addr, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Range", rng)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != statusResumeIncomplete {
		return fmt.Errorf("%s answered %d", rng, resp.StatusCode)
	}
	return nil
}

func TestAChunkSentTwiceAtOnceCountsOnce(t *testing.T) {
	t.Parallel()
	e := New(KeepContentIn(t.TempDir()))
	srv := httptest.NewServer(e)
	defer srv.Close()
	const size, half = 64 << 20, 32 << 20
	content := bytes.Repeat([]byte{1, 2, 3, 4}, size/4)
	addr := openSession(t, srv, size)
	first := fmt.Sprintf("bytes 0-%d/%d", half-1, size)
	sent := make(chan error, 2)
	for range 2 {
		go func() { sent <- put(t.Context(), addr, first, content[:half]) }()
	}
	for range 2 {
		if err := <-sent; err != nil {
			t.Fatal(err)
		}
	}
	if err := put(t.Context(), addr, fmt.Sprintf("bytes %d-%d/%d", half, size-1, size), content[half:]); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, f := range e.files {
		if f.Name == "big.bin" {
			if f.md5 != md5Hex(content) {
				t.Fatalf("the file has the md5 %s, its content %s", f.md5, md5Hex(content))
			}
			return
		}
	}
	t.Fatal("the session stored no file")
}

func TestALateAnswerToARequestThatLeftHoldsNoClose(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		e := New()
		client, stop := pipehttp.Serve(e)
		e.SetUploadPace(time.Minute, 0)
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"http://pipe/upload/drive/v3/files?uploadType=resumable", strings.NewReader(`{"name":"late.bin"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			t.Fatalf("the request got %d before the pace of a minute", resp.StatusCode)
		}
		start := time.Now()
		stop()
		if took := time.Since(start); took != 0 {
			t.Fatalf("the server closed in %v, after the answer to a request that left", took)
		}
	})
}
