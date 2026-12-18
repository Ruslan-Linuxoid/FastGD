package driveemulator

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAHeldCreateLeavesTheWaitingOnlyStored(t *testing.T) {
	t.Parallel()
	e := New()
	srv := httptest.NewServer(e)
	defer srv.Close()
	release := e.HoldUploads()
	pause := make(chan struct{})
	e.Items.locked(func() { e.hold.pause = pause })
	sent := make(chan error, 1)
	go func() { sent <- create(t, srv, "f.bin") }()
	for e.UploadsWaiting() == 0 {
		select {
		case err := <-sent:
			t.Fatalf("the create ended before it was held: %v", err)
		default:
		}
	}
	release()
	<-pause
	if e.UploadsWaiting() == 0 && !stored(e, "f.bin") {
		t.Fatal("no upload waits, and Drive does not hold f.bin")
	}
	pause <- struct{}{}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if e.UploadsWaiting() != 0 || !stored(e, "f.bin") {
		t.Fatalf("after the create %d uploads wait, f.bin stored %v", e.UploadsWaiting(), stored(e, "f.bin"))
	}
}

func create(t *testing.T, srv *httptest.Server, name string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/drive/v3/files",
		strings.NewReader(`{"name":"`+name+`"}`))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		return err
	}
	if err := resp.Body.Close(); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("create %s: %s", name, resp.Status)
	}
	return nil
}

func stored(e *Emulator, name string) bool {
	for _, f := range e.All() {
		if f.Name == name {
			return true
		}
	}
	return false
}
