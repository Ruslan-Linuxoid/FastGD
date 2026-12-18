package drivelink

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

const (
	connectTimeout = 10 * time.Second
	stallTimeout   = 5 * time.Second
	offlineCheck   = 3 * time.Second
	answerSilence  = time.Minute
	stepTimeout    = 5 * time.Second
)

type phase int

const (
	connecting phase = iota
	sending
	waiting
	answered
	receiving
)

type watched struct {
	next http.RoundTripper
	idle time.Duration
	pace *pacer
}

func (w watched) RoundTrip(req *http.Request) (*http.Response, error) {

	ctx, cancel := context.WithCancelCause(context.WithValue(req.Context(), turnTaken{}, true))
	background := Background(ctx)
	now := w.pace.clock.Now()
	r := &watch{w: w, ctx: ctx, cancel: cancel, start: now, last: now, background: background,
		hasBody: req.Body != nil && req.Body != http.NoBody}
	r.timer = w.pace.clock.AfterFunc(connectTimeout, r.fire)
	r.mu.Lock()
	r.arm()
	r.mu.Unlock()
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn:           func(string) { r.wire() },
		TLSHandshakeStart: r.step,
		GotConn:           func(httptrace.GotConnInfo) { r.connected() },
		WroteRequest:      func(httptrace.WroteRequestInfo) { r.to(waiting) },
	})
	out := req.WithContext(ctx)
	if r.hasBody {
		out.Body = &sentBody{body: req.Body, r: r}
	}
	resp, err := w.next.RoundTrip(out)
	if err != nil {
		r.end()
		return nil, r.cause(err)
	}
	r.to(answered)
	r.pause()
	resp.Body = &answerBody{body: resp.Body, r: r}
	return resp, nil
}

type watch struct {
	w       watched
	ctx     context.Context
	cancel  context.CancelCauseFunc
	start   time.Time
	hasBody bool

	background bool

	mu    sync.Mutex
	timer clock.Timer
	phase phase

	last time.Time

	paused   bool
	pausedAt time.Time
	done     bool

	wired bool
}

func (r *watch) wire() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.wired = true
	r.arm()
}

func (r *watch) step() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last = r.w.pace.clock.Now()
	r.arm()
}

func (r *watch) connected() {
	if r.hasBody {
		r.to(sending)
		return
	}
	r.to(waiting)
}

func (r *watch) to(p phase) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.phase >= p {
		return
	}
	r.phase, r.last = p, r.w.pace.clock.Now()
	r.arm()
}

func (r *watch) moved(n int, p phase) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return
	}
	if r.paused {
		r.paused = false
		r.last = r.last.Add(r.w.pace.clock.Since(r.pausedAt))
	}
	if n > 0 {
		r.last = r.w.pace.clock.Now()
		r.phase = max(r.phase, p)
	}
	r.arm()
}

func (r *watch) pause() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.paused {
		r.paused, r.pausedAt = true, r.w.pace.clock.Now()
	}
	r.timer.Stop()
}

func (r *watch) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.done = true
	r.timer.Stop()
	r.cancel(nil)
}

func (r *watch) arm() {
	if r.paused || r.done {
		return
	}
	if at := r.due(); !at.IsZero() {
		r.timer.Reset(r.w.pace.clock.Until(at))
		return
	}
	r.timer.Stop()
}

func (r *watch) fire() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.paused {
		return
	}
	if why := r.overdue(); why != nil {
		r.done = true
		r.cancel(why)
		return
	}
	r.arm()
}

func (r *watch) cause(err error) error {
	if why := context.Cause(r.ctx); errors.Is(why, driveerrors.ErrStalled) {
		return why
	}
	return err
}

type sentBody struct {
	body io.ReadCloser
	r    *watch
}

func (b *sentBody) Read(p []byte) (int, error) {
	b.r.pause()
	n, err := b.body.Read(p)
	if errors.Is(err, io.EOF) {
		b.r.moved(n, sending)
		b.r.to(waiting)
		return n, err
	}
	b.r.moved(n, sending)
	return n, err
}

func (b *sentBody) Close() error { return b.body.Close() }

type answerBody struct {
	body io.ReadCloser
	r    *watch
}

func (b *answerBody) Read(p []byte) (int, error) {
	b.r.moved(0, waiting)
	n, err := b.body.Read(p)
	b.r.moved(n, receiving)
	b.r.pause()
	if err != nil {
		b.r.end()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return n, b.r.cause(err)
	}
	return n, err
}

func (b *answerBody) Close() error {
	b.r.end()
	return b.body.Close()
}
