package inprocess_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
)

func TestTheEndOfTheContextEndsTheRequest(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	defer close(release)
	slow := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://emulator/drive/v3/about", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := inprocess.Transport(slow).RoundTrip(req)
	if err == nil {
		resp.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a request of an ended context gives %v, want context.Canceled", err)
	}
}
