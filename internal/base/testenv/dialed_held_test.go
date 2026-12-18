package testenv

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

func TestTheEndOfTheConnectionsWaitsForACloseNetHTTPHoldsBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := pipeDialer{failed: make(chan struct{}), release: make(chan struct{}), once: new(sync.Once)}
		d := &dialed{dialer: p}

		resp := pipeGet(t, d)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		done := make(chan struct{})
		go func() {
			d.end(t)
			close(done)
		}()
		<-p.failed
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("the end returned before net/http closed the connection")
		default:
		}
		close(p.release)
		<-done
	})
}

func TestTheEndOfTheConnectionsFailsForAResponseLeftUnread(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		d := &dialed{dialer: pipeDialer{}}
		resp := pipeGet(t, d)
		rec := &recorded{TB: t}
		d.end(rec)
		_ = resp.Body.Close()
		if len(rec.errs) != 1 || !strings.Contains(rec.errs[0], "a response left unread") {
			t.Errorf("the end failed the test with %q, want the response left unread", rec.errs)
		}
	})
}

func pipeGet(t *testing.T, d *dialed) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://pipe/", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := d.client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

type pipeDialer struct {
	failed, release chan struct{}
	once            *sync.Once
}

func (p pipeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	go answer(server)
	return heldConn{client, p}, nil
}

type heldConn struct {
	net.Conn

	p pipeDialer
}

func (c heldConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if err != nil && c.p.release != nil {
		c.p.once.Do(func() { close(c.p.failed) })
		<-c.p.release
	}
	return n, err
}

func answer(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	for {
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		_, _ = io.Copy(io.Discard, req.Body)
		if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\na body"); err != nil {
			return
		}
	}
}

type recorded struct {
	testing.TB

	errs []string
}

func (r *recorded) Helper() {}

func (r *recorded) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}
