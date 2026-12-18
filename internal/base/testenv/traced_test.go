package testenv

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptrace"
	"testing"
)

type readHalf struct{ wrote, atHalf *bool }

func (h readHalf) RoundTrip(r *http.Request) (*http.Response, error) {
	if _, err := io.CopyN(io.Discard, r.Body, smallBody); err != nil {
		return nil, err
	}
	*h.atHalf = *h.wrote
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: r}, nil
}

func TestABodyIsWrittenOnceReadWhole(t *testing.T) {
	t.Parallel()
	var wrote, atHalf bool
	ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
		WroteRequest: func(httptrace.WroteRequestInfo) { wrote = true },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://emulator/upload",
		bytes.NewReader(make([]byte, 2*smallBody)))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := traced{readHalf{&wrote, &atHalf}}.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if atHalf || !wrote {
		t.Fatalf("written at half the body %v, at the end %v; want only at the end", atHalf, wrote)
	}
}
