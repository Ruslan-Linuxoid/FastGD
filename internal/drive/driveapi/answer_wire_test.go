package driveapi_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
)

type wire struct {
	emu *driveemulator.Emulator
	cl  *driveapi.Client
	l   *pipeListener

	firstTry   error
	firstTryAt time.Time
}

func onTheWire(t *testing.T, test func(t *testing.T, w *wire)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		w := &wire{emu: driveemulator.New(), l: newPipeListener()}
		srv := &http.Server{Handler: w.emu, ReadHeaderTimeout: time.Minute}
		go func() { _ = srv.Serve(w.l) }()
		link := drivelink.New(drivelink.Options{Base: &http.Transport{DialContext: w.l.dial}})
		cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator", Link: link})
		if err != nil {
			t.Fatal(err)
		}
		w.cl = cl
		test(t, w)
		link.Client().CloseIdleConnections()
		_ = srv.Close()

		time.Sleep(time.Minute)
	})
}

func (w *wire) upload(t *testing.T, size int) (*driveapi.File, error) {
	t.Helper()
	ctx := driveapi.InBackground(context.Background())
	if w.firstTry == nil {
		ctx = driveapi.OnRetry(ctx, func(err error, _ time.Duration) {
			if w.firstTry == nil {
				w.firstTry, w.firstTryAt = err, time.Now()
			}
		})
	}
	ids, err := w.cl.GenerateIDs(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	return driveupload.New(w.cl).CreateFile(ctx, ids[0], "a.txt", w.emu.Root(), "text/plain", time.Now(),
		int64(size), func() io.Reader { return strings.NewReader(strings.Repeat("a", size)) })
}

func (w *wire) uploads() (n int) {
	for _, r := range w.emu.Requests() {
		if strings.HasPrefix(r.Path, "/upload/") {
			n++
		}
	}
	return n
}

type pipeListener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once

	readsUpTo int64

	hangs bool

	mu     sync.Mutex
	served []net.Conn

	stoppedAt time.Time
}

func newPipeListener() *pipeListener {
	return &pipeListener{conns: make(chan net.Conn), done: make(chan struct{})}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		l.mu.Lock()
		l.served = append(l.served, c)
		l.mu.Unlock()
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr{} }

func (l *pipeListener) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	if l.hangs {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-l.done:
			return nil, net.ErrClosed
		}
	}
	client, server := net.Pipe()
	if l.readsUpTo > 0 {
		server = &stoppingConn{Conn: server, l: l}
	}
	select {
	case l.conns <- server:
		return client, nil
	case <-l.done:
		return nil, net.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *pipeListener) cut() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.served {
		_ = c.Close()
	}
}

type stoppingConn struct {
	net.Conn

	l    *pipeListener
	read int64
}

func (c *stoppingConn) Read(b []byte) (int, error) {
	if left := c.l.readsUpTo - c.read; left <= 0 {
		c.l.mu.Lock()
		if c.l.stoppedAt.IsZero() {
			c.l.stoppedAt = time.Now()
		}
		c.l.mu.Unlock()
		<-c.l.done
		return 0, net.ErrClosed
	} else if int64(len(b)) > left {
		b = b[:left]
	}
	n, err := c.Conn.Read(b)
	c.read += int64(n)
	return n, err
}

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }
