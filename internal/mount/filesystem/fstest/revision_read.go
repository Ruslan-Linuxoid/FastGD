//go:build testhooks

package fstest

import (
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func InPollWindow(env *testenv.Env) func(fn func()) (wait func()) {
	var next atomic.Pointer[func()]
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(step string) error {
			if step != drivechanges.FaultPoll {
				return nil
			}
			if fn := next.Swap(nil); fn != nil {
				(*fn)()
			}
			return nil
		}
	}
	return func(fn func()) func() {
		done := make(chan struct{})
		run := func() {
			go func() {
				fn()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(time.Second):
			}
		}
		next.Store(&run)
		return func() { <-done }
	}
}
