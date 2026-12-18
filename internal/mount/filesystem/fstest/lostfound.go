//go:build testhooks

package fstest

import (
	"errors"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func KillAfter(env *testenv.Env, step string) *atomic.Bool {
	killed := &atomic.Bool{}
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(at string) error {
			if ofOtherParts(at) {
				return nil
			}
			if at == step {
				killed.Store(true)
			}
			if killed.Load() {
				return errors.New("killed")
			}
			return nil
		}
	}
	return killed
}

func ofOtherParts(step string) bool {
	if _, err := strconv.ParseInt(step, 10, 64); err == nil {
		return true
	}
	others := []string{upload.Sealing, drivechanges.FaultPoll, filesystem.OpenStep, filesystem.StrandedStep}
	return localedits.IsStep(step) || slices.Contains(others, step)
}
