//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

const logHold = 3 * max(pollEvery, copyEvery)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer

	more chan struct{}
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.more != nil {
		close(s.more)
		s.more = nil
	}
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (s *syncBuffer) waitFor(what string) {
	for {
		s.mu.Lock()
		if strings.Contains(s.b.String(), what) {
			s.mu.Unlock()
			return
		}
		if s.more == nil {
			s.more = make(chan struct{})
		}
		more := s.more
		s.mu.Unlock()
		<-more
	}
}

func lagged(out io.Writer, lag time.Duration) io.Writer {
	if lag == 0 {
		return out
	}
	return lagWriter{out, lag}
}

type lagWriter struct {
	out io.Writer
	lag time.Duration
}

func (l lagWriter) Write(p []byte) (int, error) {
	b := bytes.Clone(p)
	fast.AfterFunc(onFast(l.lag), func() { _, _ = l.out.Write(b) })
	return len(p), nil
}

func (d *daemon) waitLog(what string) {
	d.t.Helper()
	waitFor(d.t, "the log to tell "+what, func() bool { return strings.Contains(d.out.String(), what) })
}

func (d *daemon) logsOnce(what string) {
	d.t.Helper()
	d.waitLog(what)
	fast.Sleep(logHold)
	if n := strings.Count(d.out.String(), what); n != 1 {
		d.t.Errorf("the log tells %q %d times, want once:\n%s", what, n, d.out)
	}
}

func TestALineOfTheLogThatComesLateIsWaitedFor(t *testing.T) {
	d := newDaemon(t, startEmu(t))
	d.logLag = 3 * time.Second
	d.start()
	d.logsOnce("msg=mounted")
}

func endedLine(pid int) string { return fmt.Sprintf("harness: daemon pid %d ended", pid) }

func waitEnd(cmd *exec.Cmd, out io.Writer, logged func(), done chan<- struct{}) {
	_, _ = fmt.Fprintf(out, "harness: daemon pid %d started at %s\n", cmd.Process.Pid, stamp())
	err := cmd.Wait()
	logged()
	_, _ = fmt.Fprintf(out, "%s at %s: %v, wait %v\n", endedLine(cmd.Process.Pid), stamp(), cmd.ProcessState, err)
	close(done)
}

func stamp() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
