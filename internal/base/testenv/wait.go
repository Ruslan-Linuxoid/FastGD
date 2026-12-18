package testenv

import (
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv/wallclock"
)

func WaitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	now, limit := WallNow, 5*time.Second
	if OnBubbleTime() {
		now, limit = time.Now, 10*time.Minute
	} else if refused := wallWaitRefused(testDir(t.Name()), t.Name()); refused != "" {
		t.Fatal(refused)
	}
	deadline := now().Add(limit)
	for !cond() {
		if now().After(deadline) {
			t.Fatalf("condition not reached within %v", limit)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func wallWaitRefused(dir, name string) string {
	top, _, _ := strings.Cut(name, "/")
	if wallclock.Named(dir, top) {
		return ""
	}
	return top + " waits on the wall clock, outside a bubble of synctest: run it in one, or name it in " +
		"internal/base/testenv/wallclock with why it cannot"
}

func modulePath() string {
	mod, _, _ := strings.Cut(runtime.FuncForPC(reflect.ValueOf(modulePath).Pointer()).Name(), "internal/base/testenv.")
	return mod
}

func testDir(name string) string {
	top, _, _ := strings.Cut(name, "/")
	pc := make([]uintptr, 64)
	frames := runtime.CallersFrames(pc[:runtime.Callers(2, pc)])
	for {
		f, more := frames.Next()
		pkg, fn := splitFunc(f.Function)
		if fn == top || strings.HasPrefix(fn, top+".") {
			return strings.TrimSuffix(strings.TrimPrefix(pkg, modulePath()), "_test")
		}
		if !more {
			return ""
		}
	}
}

func splitFunc(f string) (pkg, fn string) {
	slash := strings.LastIndex(f, "/") + 1
	dot := strings.Index(f[slash:], ".")
	if dot < 0 {
		return f, ""
	}
	return f[:slash+dot], f[slash+dot+1:]
}

func WallNow() time.Time {
	var tv syscall.Timeval
	if err := syscall.Gettimeofday(&tv); err != nil {
		panic(err)
	}
	return time.Unix(tv.Unix())
}
