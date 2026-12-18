//go:build testhooks

package fstest

import (
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func AtStep(env *testenv.Env, step string) (set func(fn func())) {
	var at atomic.Pointer[func()]
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(s string) error {
			if fn := at.Load(); s == step && fn != nil {
				(*fn)()
			}
			return nil
		}
	}
	return func(fn func()) {
		if fn == nil {
			at.Store(nil)
			return
		}
		at.Store(&fn)
	}
}
