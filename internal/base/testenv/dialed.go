package testenv

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

const dialedEnd = 10 * time.Second

type dialed struct {
	dialer interface {
		DialContext(ctx context.Context, network, addr string) (net.Conn, error)
	}

	mu    sync.Mutex
	conns []*dialedConn
}

type dialedConn struct {
	net.Conn

	once   sync.Once
	closed chan struct{}
}

func (c *dialedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { close(c.closed) })
	return err
}

func (d *dialed) client() *http.Client {
	return &http.Client{Transport: &http.Transport{DialContext: d.dial}}
}

func (d *dialed) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := d.dialer
	if dialer == nil {
		dialer = new(net.Dialer)
	}
	c, err := dialer.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	dc := &dialedConn{Conn: c, closed: make(chan struct{})}
	d.mu.Lock()
	d.conns = append(d.conns, dc)
	d.mu.Unlock()
	return dc, nil
}

func (d *dialed) end(tb testing.TB) {
	tb.Helper()
	d.mu.Lock()
	conns := d.conns
	d.mu.Unlock()
	for _, c := range conns {
		_ = c.Conn.Close()
	}
	deadline := time.After(dialedEnd)
	for _, c := range conns {
		select {
		case <-c.closed:
		case <-deadline:
			tb.Errorf("testenv: net/http did not close a connection to %s: a response left unread", c.RemoteAddr())
			return
		}
	}
}
