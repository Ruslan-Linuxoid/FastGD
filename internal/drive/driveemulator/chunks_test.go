package driveemulator

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmulatorTurnsAwayChunksDriveTurnsAway(t *testing.T) {
	t.Parallel()
	e := New()
	srv := httptest.NewServer(e)
	defer srv.Close()
	const size = 1 << 20
	addr := openSession(t, srv, size)
	send := func(from, to int64, body int) int {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, addr, bytes.NewReader(make([]byte, body)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to-1, size))
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := send(0, 100000, 100000); code != http.StatusBadRequest {
		t.Fatalf("a chunk that ends at 100000 got %d, want 400", code)
	}
	if code := send(0, 256<<10, 1000); code != http.StatusBadRequest {
		t.Fatalf("a chunk with a body shorter than its range got %d, want 400", code)
	}
	if code := send(0, 256<<10, 256<<10); code != http.StatusPermanentRedirect {
		t.Fatalf("a chunk of 256 KiB got %d, want 308", code)
	}
	if got := e.SessionBytes(); got != 256<<10 {
		t.Fatalf("the session holds %d bytes, want the one chunk that was taken", got)
	}
}

func TestCutChunkKeepsWholeUnitsOf256KiB(t *testing.T) {
	t.Parallel()
	e := New()
	srv := httptest.NewServer(e)
	defer srv.Close()
	const size = 1 << 20
	addr := openSession(t, srv, size)
	e.Sessions.CutUploads(1, 300<<10)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, addr, bytes.NewReader(make([]byte, 768<<10)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", 768<<10-1, size))
	if resp, err := srv.Client().Do(req); err == nil {
		resp.Body.Close()
		t.Fatalf("the cut chunk got %d, want a broken connection", resp.StatusCode)
	}
	if got := e.SessionBytes(); got != 256<<10 {
		t.Fatalf("after a cut at 300 KiB the session holds %d bytes, want 256 KiB", got)
	}
}
