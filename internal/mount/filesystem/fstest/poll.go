//go:build testhooks

package fstest

import (
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TickBothClocks(env *testenv.Env, d time.Duration) {
	for ; d > 0; d -= time.Second {
		env.Clock.Advance(time.Second)
		time.Sleep(time.Second)
	}
}
