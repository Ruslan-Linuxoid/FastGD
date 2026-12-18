//go:build testhooks

package fstest

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func ChangesPages(env *testenv.Env) (n int) {
	for _, r := range env.Emu.Requests() {
		if r.Path == "/drive/v3/changes" {
			n++
		}
	}
	return n
}
