package pipehttp

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

func TestAStopWaitsForTheAnswerUnderWay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ended := false
		client, stop := Serve(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			time.Sleep(time.Minute)
			ended = true
		}))
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://pipe/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			t.Fatal("a request that left before its answer got one")
		}
		stop()
		if !ended {
			t.Fatal("the stop returned before the answer under way ended")
		}
	})
}
