package mountcommands

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

func Socket(cacheDir string) string { return filepath.Join(cacheDir, "control.sock") }

type Syncer interface {
	SyncNow(ctx context.Context) (left int, err error)
}

func Serve(path string, daemon Syncer, binder Binder, log *slog.Logger) (stop func(), err error) {
	return server{requestWait: requestWait}.serve(path, daemon, binder, log)
}

type server struct {
	requestWait time.Duration
	keyFrom     uint32
}

func (s server) serve(path string, daemon Syncer, binder Binder, log *slog.Logger) (stop func(), err error) {

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	return s.serveOn(ln, daemon, binder, log), nil
}

func (s server) serveOn(ln net.Listener, daemon Syncer, binder Binder, log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var requests sync.WaitGroup
	requests.Go(func() {
		acceptAll(ln, log, func(conn net.Conn) {
			requests.Go(func() {
				defer conn.Close()

				_ = conn.SetReadDeadline(clock.Real{}.Now().Add(s.requestWait))
				defer context.AfterFunc(ctx, func() { _ = conn.SetReadDeadline(clock.Real{}.Now()) })()
				s.answer(ctx, conn, daemon, binder, log)
			})
		})
	})
	var once sync.Once
	return func() {
		once.Do(func() {
			cancel()
			ln.Close()
			requests.Wait()
		})
	}
}

const acceptPause = 100 * time.Millisecond

func acceptAll(ln net.Listener, log *slog.Logger, serve func(net.Conn)) {
	failing := false
	for {
		conn, err := ln.Accept()
		switch {
		case errors.Is(err, net.ErrClosed):
			return
		case err != nil:
			if !failing {
				log.Warn("accept a connection of the control socket; it is tried again", "err", err)
			}
			failing = true
			clock.Real{}.Sleep(acceptPause)
		default:
			failing = false
			serve(conn)
		}
	}
}

const requestWait = 5 * time.Second

func (s server) answer(ctx context.Context, conn net.Conn, daemon Syncer, binder Binder, log *slog.Logger) {
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return
	}
	req := strings.TrimSpace(line)
	if text, ok := strings.CutPrefix(req, keyRequest); ok {
		writeAnswer(conn, s.answerKey(conn, daemon, text))
		return
	}
	if body, ok := strings.CutPrefix(req, mountRequest); ok {
		ctx, cancel := whileOpen(ctx, conn)
		defer cancel()
		writeAnswer(conn, answerMount(ctx, binder, body, log))
		return
	}
	switch req {
	case "sync":
		log.Info("a sync was asked for")
		left, err := daemon.SyncNow(ctx)
		writeAnswer(conn, syncAnswer(left, err))
	default:
		fmt.Fprintf(conn, "error unknown request %q\n", req)
	}
}

func writeAnswer(conn net.Conn, answer string) {
	fmt.Fprintln(conn, strings.ReplaceAll(answer, "\n", "; "))
}

func whileOpen(ctx context.Context, conn net.Conn) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	_ = conn.SetReadDeadline(time.Time{})
	go func() {
		var b [1]byte
		_, _ = conn.Read(b[:])
		cancel()
	}()
	return ctx, cancel
}

func syncAnswer(left int, err error) string {
	if err != nil {
		return fmt.Sprintf("error %v", err)
	}
	return fmt.Sprintf("left %d", left)
}

func parseSyncAnswer(line string) (left int, err error) {
	count, isLeft := strings.CutPrefix(line, "left ")
	left, err = strconv.Atoi(count)
	if !isLeft || err != nil {
		return 0, fmt.Errorf("the daemon answered: %s", strings.TrimPrefix(line, "error "))
	}
	return left, nil
}

var ErrNotRunning = errors.New("the daemon is not running")

var ErrNoAnswer = errors.New("the daemon does not answer")

type unanswered string

func (e unanswered) Error() string { return string(e) }

func (unanswered) Is(target error) bool { return target == ErrNoAnswer }

func ask(path, req string, wait time.Duration) (string, error) {
	conn, err := (&net.Dialer{}).DialContext(context.Background(), "unix", path)
	if errors.Is(err, os.ErrPermission) {
		return "", fmt.Errorf("the socket of the daemon, %s, is not yours: run the command as the user of the daemon, "+
			"with sudo -u fastgd (%w)", path, errors.Unwrap(err))
	}
	if err != nil {
		return "", fmt.Errorf("%w: nobody answers at %s (%w)", ErrNotRunning, path, errors.Unwrap(err))
	}
	defer conn.Close()
	return converse(conn, req, wait)
}

func converse(conn net.Conn, req string, wait time.Duration) (string, error) {
	if wait > 0 {
		_ = conn.SetDeadline(clock.Real{}.Now().Add(wait))
	}
	if _, err := fmt.Fprintln(conn, req); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return "", unanswered(fmt.Sprintf("%v: no answer within %s", ErrNoAnswer, wait))
	}
	if err != nil {
		return "", unanswered(fmt.Sprintf("the daemon gave no answer: %v", err))
	}
	return strings.TrimSpace(line), nil
}

const AnswerWait = 10 * time.Second

type Client struct {
	CacheDir, Places string
	Wait             time.Duration
}

func (c Client) Sync() (left int, err error) {
	got, err := c.whileAnswering(func() (string, error) { return ask(Socket(c.CacheDir), "sync", 0) })
	if err != nil {
		return 0, err
	}
	return parseSyncAnswer(got)
}
