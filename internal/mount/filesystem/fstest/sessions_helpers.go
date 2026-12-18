//go:build testhooks

package fstest

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

const SessionFrom = 1 << 20

func SmallSessions(env *testenv.Env) {
	tune := env.Tune
	env.Tune = func(o *filesystem.Options) {
		if tune != nil {
			tune(o)
		}
		o.Tune.ResumableFrom = SessionFrom
	}
}
