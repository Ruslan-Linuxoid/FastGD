package roothelper

import (
	"net"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTheEndOfAWatchEndsItsRead(t *testing.T) {
	s := newCopyStand(t)
	ours, theirs := net.Pipe()
	served := make(chan error, 1)
	go func() { served <- s.th.serveWatch(theirs) }()
	_ = ours.Close()
	select {
	case err := <-served:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the watch did not end with its connection")
	}
	buf := make([]byte, 1<<20)
	if stacks := string(buf[:runtime.Stack(buf, true)]); strings.Contains(stacks, "watch.(*watcher).read(") {
		t.Fatalf("a read of the watch outlived it:\n%s", stacks)
	}
}
