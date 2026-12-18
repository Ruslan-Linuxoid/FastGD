package drivelink

import (
	"cmp"
	"context"
	"maps"
	"net"
	"net/http"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

const Scope = "https://www.googleapis.com/auth/drive"

type Link struct {
	pace  *pacer
	queue *queue

	base   http.RoundTripper
	header http.Header
}

type Options struct {
	Limits Limits

	Header http.Header

	Base http.RoundTripper

	Clock clock.Clock
}

func New(o Options) *Link {
	pace := newPacer(o.Limits, cmp.Or[clock.Clock](o.Clock, clock.Real{}))
	l := &Link{pace: pace, queue: &queue{pace: pace, aged: pace.lim.RetryFor}, base: o.Base, header: o.Header}
	if l.base == nil {
		l.base = driveTransport()
	}
	return l
}

func (l *Link) Client() *http.Client { return &http.Client{Transport: linkTrip{l}} }

func (l *Link) Watch(next http.RoundTripper) http.RoundTripper {
	return watched{next: next, idle: l.pace.lim.IdleRead, pace: l.pace}
}

func (l *Link) Turn(ctx context.Context, units int, write bool) (*Spend, error) {
	return l.queue.wait(ctx, units, write, Background(ctx))
}

func (l *Link) Spent(s *Spend, v driveerrors.Verdict, write bool) {
	if v == driveerrors.Offline {
		l.pace.giveBack(s)
		l.queue.grant()
	}
	if v == driveerrors.RateLimited {
		l.pace.rate(write).refused(l.pace.clock.Now())
	}
	l.pace.note(v)
}

func (l *Link) Note(v driveerrors.Verdict) { l.pace.note(v) }

func (l *Link) Limits() Limits { return l.pace.lim }

func (l *Link) Clock() clock.Clock { return l.pace.clock }

func (l *Link) Offline() bool { return l.pace.isOffline() }

func (l *Link) Reconnects() <-chan struct{} { return l.pace.back }

type linkTrip struct{ l *Link }

func (t linkTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	if len(t.l.header) > 0 {
		req = req.Clone(req.Context())
		maps.Copy(req.Header, t.l.header)
	}
	if req.Context().Value(turnTaken{}) != nil {
		return t.l.base.RoundTrip(req)
	}
	s, err := t.l.Turn(req.Context(), 0, false)
	if err != nil {
		return nil, err
	}
	resp, err := t.l.base.RoundTrip(req)
	v, _, _ := driveerrors.Judge(req.Context(), err, false)
	if err == nil && resp.StatusCode == http.StatusTooManyRequests {
		v = driveerrors.RateLimited
	}
	t.l.Spent(s, v, false)
	return resp, err
}

func (t linkTrip) CloseIdleConnections() {
	if c, ok := t.l.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

type turnTaken struct{}

func driveTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()

	const keepAlive = 30 * time.Second
	t.DialContext = (&net.Dialer{Timeout: connectTimeout, KeepAlive: keepAlive}).DialContext
	t.TLSHandshakeTimeout = connectTimeout
	t.ResponseHeaderTimeout = answerSilence
	return t
}

type backgroundKey struct{}

func InBackground(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

func Promptly(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, false)
}

func Background(ctx context.Context) bool {
	b, _ := ctx.Value(backgroundKey{}).(bool)
	return b
}
