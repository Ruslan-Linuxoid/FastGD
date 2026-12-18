package inprocess

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"syscall"
)

func Transport(h http.Handler) http.RoundTripper { return inProcess{h} }

type inProcess struct{ h http.Handler }

func (t inProcess) RoundTrip(r *http.Request) (*http.Response, error) {

	req := r.Clone(r.Context())
	if req.Body == nil {
		req.Body = http.NoBody
	}
	pr, pw := io.Pipe()
	w := &streamed{header: http.Header{}, ready: make(chan struct{}), dropped: make(chan struct{}), body: pw}
	go func() {

		defer req.Body.Close()
		defer func() {
			if p := recover(); p != nil {
				if p != http.ErrAbortHandler {
					panic(p)
				}
				w.drop()
				pw.CloseWithError(syscall.ECONNRESET)
				return
			}
			w.WriteHeader(http.StatusOK)
			_ = pw.Close()
		}()
		t.h.ServeHTTP(w, req)
	}()

	context.AfterFunc(r.Context(), func() {
		pr.CloseWithError(r.Context().Err())
		_ = req.Body.Close()
	})
	select {
	case <-w.ready:
	case <-w.dropped:
		return nil, syscall.ECONNRESET
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	size := int64(-1)
	if n, err := strconv.ParseInt(w.sent.Get("Content-Length"), 10, 64); err == nil {
		size = n
	}
	return &http.Response{Status: fmt.Sprintf("%d %s", w.code, http.StatusText(w.code)), StatusCode: w.code,
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: w.sent, Body: pr, ContentLength: size, Request: r}, nil
}

type streamed struct {
	header  http.Header
	sent    http.Header
	code    int
	once    sync.Once
	ready   chan struct{}
	dropped chan struct{}
	body    *io.PipeWriter
}

func (w *streamed) Header() http.Header { return w.header }

func (w *streamed) WriteHeader(code int) {
	w.once.Do(func() {
		w.code, w.sent = code, w.header.Clone()
		close(w.ready)
	})
}

func (w *streamed) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(b)
}

func (w *streamed) drop() { w.once.Do(func() { close(w.dropped) }) }
