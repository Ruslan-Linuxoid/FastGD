//go:build testhooks

package daemon

import (
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func driveURL(*config.Config) string { return os.Getenv(driveURLEnv) }

const helperLogEnv = "FASTGD_HELPER_LOG"

func helperOut() (*os.File, error) {
	p := os.Getenv(helperLogEnv)
	if p == "" {
		return os.Stderr, nil
	}

	return os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
}

func testFault(log *slog.Logger) (func(string) error, error) {
	var pause func(string) error
	if v := os.Getenv(pauseAtEnv); v != "" {
		var err error
		if pause, err = pauseAt(v, log); err != nil {
			return nil, err
		}
	}
	return faultOf(pause, dieAfter(log)), nil
}

const dieAfterEnv = "FASTGD_DIE_AFTER"

const pauseAtEnv = "FASTGD_PAUSE_AT"

func pauseAt(v string, log *slog.Logger) (func(string) error, error) {
	step, d, ok := strings.Cut(v, "=")
	wait, err := time.ParseDuration(d)
	if !ok || err != nil || wait < 0 {
		return nil, fmt.Errorf("%s=%q is not STEP=DURATION", pauseAtEnv, v)
	}
	log.Warn("the daemon waits at a step: this is for tests", "env", pauseAtEnv, "step", step, "wait", wait)
	return func(at string) error {
		if at == step {
			log.Warn("the daemon waits at the step", "step", step)

			clock.Real{}.Sleep(wait)
		}
		return nil
	}, nil
}

func faultOf(faults ...func(string) error) func(string) error {
	faults = slices.DeleteFunc(faults, func(f func(string) error) bool { return f == nil })
	if len(faults) == 0 {
		return nil
	}
	return func(at string) error {
		for _, f := range faults {
			if err := f(at); err != nil {
				return err
			}
		}
		return nil
	}
}

func dieAfter(log *slog.Logger) func(string) error {
	step := os.Getenv(dieAfterEnv)
	if step == "" {
		return nil
	}
	log.Warn("the daemon kills itself in a move into Lost and Found: this is for tests", "env", dieAfterEnv, "after",
		step)
	return func(at string) error {
		if at == step {
			_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)

			select {}
		}
		return nil
	}
}

func testClock(log *slog.Logger) (clock.Clock, error) {
	v := os.Getenv(ClockEnv)
	if v == "" {
		return clock.Real{}, nil
	}
	k, at, ok := strings.Cut(v, "@")
	n, errK := strconv.Atoi(k)
	ns, errAt := strconv.ParseInt(at, 10, 64)
	if !ok || errK != nil || errAt != nil || n < 1 {
		return nil, fmt.Errorf("%s=%q is not K@START", ClockEnv, v)
	}
	log.Warn("the daemon runs on a fast clock: this is for tests", "env", ClockEnv, "times", n)
	return clock.Scaled{At: time.Unix(0, ns), K: n}, nil
}
