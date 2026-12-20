package testenv

import (
	"syscall"
	"testing"
	"time"
)

func WaitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	if !OnBubbleTime() {
		t.Fatal("WaitUntil waits only in a bubble of synctest: run the test in one")
	}
	const limit = 10 * time.Minute
	deadline := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("condition not reached within %v", limit)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func WallNow() time.Time {
	var tv syscall.Timeval
	if err := syscall.Gettimeofday(&tv); err != nil {
		panic(err)
	}
	return time.Unix(tv.Unix())
}
