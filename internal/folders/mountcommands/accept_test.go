package mountcommands

import (
	"log/slog"
	"net"
	"syscall"
	"testing"
)

type failingListener struct {
	net.Listener

	conn  net.Conn
	calls int
}

func (l *failingListener) Accept() (net.Conn, error) {
	l.calls++
	switch l.calls {
	case 1:
		return nil, &net.OpError{Op: "accept", Net: "unix", Err: syscall.EMFILE}
	case 2:
		return l.conn, nil
	}
	return nil, net.ErrClosed
}

func TestTheSocketAcceptsAgainAfterAFailure(t *testing.T) {
	t.Parallel()
	conn, other := net.Pipe()
	defer other.Close()
	ln := &failingListener{conn: conn}
	var served []net.Conn
	acceptAll(ln, slog.New(slog.DiscardHandler), func(c net.Conn) { served = append(served, c) })
	if len(served) != 1 || served[0] != conn || ln.calls != 3 {
		t.Fatalf("the socket served %v in %d accepts, want the connection after the failure", served, ln.calls)
	}
}
