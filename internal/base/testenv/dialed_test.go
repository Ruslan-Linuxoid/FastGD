package testenv

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheEndOfTheConnectionsOfAClientWaitsForNetHTTPToCloseThem(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "a body")
	}))
	t.Cleanup(srv.Close)
	d := new(dialed)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := d.client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	d.end(t)
	if len(d.conns) != 1 {
		t.Fatalf("the client dialed %d connections, want 1", len(d.conns))
	}
	select {
	case <-d.conns[0].closed:
	default:
		t.Error("the end returned before net/http closed the connection")
	}
}
