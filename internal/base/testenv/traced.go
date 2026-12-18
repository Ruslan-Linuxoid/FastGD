package testenv

import (
	"io"
	"net/http"
	"net/http/httptrace"
	"sync"
)

type traced struct{ next http.RoundTripper }

func Traced(next http.RoundTripper) http.RoundTripper { return traced{next} }

func (t traced) RoundTrip(r *http.Request) (*http.Response, error) {
	trace := httptrace.ContextClientTrace(r.Context())
	if trace == nil {
		return t.next.RoundTrip(r)
	}
	wrote := sync.OnceFunc(func() {
		if trace.WroteRequest != nil {
			trace.WroteRequest(httptrace.WroteRequestInfo{})
		}
	})

	if r.Body == nil || r.Body == http.NoBody || r.ContentLength >= 0 && r.ContentLength < smallBody {
		wrote()
	} else {
		r = r.Clone(r.Context())
		r.Body = &readUntilEOF{ReadCloser: r.Body, eof: wrote}
	}
	resp, err := t.next.RoundTrip(r)
	wrote()
	if err == nil && trace.GotFirstResponseByte != nil {
		trace.GotFirstResponseByte()
	}
	return resp, err
}

const smallBody = 64 << 10

type readUntilEOF struct {
	io.ReadCloser

	eof func()
}

func (r *readUntilEOF) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if err == io.EOF {
		r.eof()
	}
	return n, err
}
