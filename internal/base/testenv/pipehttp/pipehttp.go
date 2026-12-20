package pipehttp

import (
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv/pipenet"
)

const readHeaderWithin = time.Minute

func Client(tb testing.TB, h http.Handler) *http.Client {
	tb.Helper()
	client, stop := Serve(h)
	tb.Cleanup(stop)
	return client
}

func Serve(h http.Handler) (client *http.Client, stop func()) {
	l := pipenet.Listen()
	c := &conns{open: map[net.Conn]bool{}}
	srv := &http.Server{ReadHeaderTimeout: readHeaderWithin, Handler: h, ConnState: c.track}
	served := make(chan struct{})
	go func() {
		defer close(served)
		_ = srv.Serve(l)
	}()
	tr := &http.Transport{DialContext: l.Dial}
	return &http.Client{Transport: tr}, func() {
		tr.CloseIdleConnections()
		c.close()
		_ = srv.Close()
		<-served
		c.ended.Wait()
	}
}

type conns struct {
	mu     sync.Mutex
	closed bool
	open   map[net.Conn]bool
	ended  sync.WaitGroup
}

func (c *conns) track(conn net.Conn, state http.ConnState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch state {
	case http.StateNew:
		if c.closed {
			_ = conn.Close()
			return
		}
		c.open[conn] = true
		c.ended.Add(1)
	case http.StateClosed, http.StateHijacked:
		if c.open[conn] {
			delete(c.open, conn)
			c.ended.Done()
		}
	case http.StateActive, http.StateIdle:
	}
}

func (c *conns) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
}
