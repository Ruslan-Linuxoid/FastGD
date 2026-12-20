package daemon

import (
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

const ClockEnv = "FASTGD_CLOCK"

type overrides struct {
	size, least int64
	grace       time.Duration
	shelveFault func(string) error

	clock clock.Clock

	pollEvery, copyEvery, leastBackoff, resealSpread time.Duration
}

func testOverrides(cfg *config.Config, log *slog.Logger) (overrides, error) {
	size, least, err := cacheLimit(cfg, log)
	if err != nil {
		return overrides{}, err
	}
	grace, err := stopGrace(log)
	if err != nil {
		return overrides{}, err
	}
	fault, err := testFault(log)
	if err != nil {
		return overrides{}, err
	}
	clk, err := testClock(log)
	if err != nil {
		return overrides{}, err
	}
	o := overrides{size: size, least: least, grace: grace, shelveFault: fault, clock: clk}
	for _, t := range []struct {
		env string
		to  *time.Duration
	}{
		{pollEveryEnv, &o.pollEvery}, {copyEveryEnv, &o.copyEvery},
		{leastBackoffEnv, &o.leastBackoff}, {resealSpreadEnv, &o.resealSpread},
	} {
		if *t.to, err = interval(t.env, log); err != nil {
			return overrides{}, err
		}
	}
	return o, nil
}

const (
	pollEveryEnv    = "FASTGD_POLL_EVERY"
	copyEveryEnv    = "FASTGD_COPY_EVERY"
	leastBackoffEnv = "FASTGD_LEAST_BACKOFF"
	resealSpreadEnv = "FASTGD_RESEAL_SPREAD"
)

func interval(env string, log *slog.Logger) (time.Duration, error) {
	v := os.Getenv(env)
	if v == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s=%q is not a time above 0", env, v)
	}
	log.Warn("an interval of the daemon comes from the environment: this is for tests", "env", env, "interval", d)
	return d, nil
}

func cacheLimit(cfg *config.Config, log *slog.Logger) (size, least int64, err error) {
	size, least = cfg.CacheSize, int64(config.MinCacheSize)
	if size == 0 {
		size = math.MaxInt64
	}
	v := os.Getenv(cacheLimitEnv)
	if v == "" {
		return size, least, nil
	}
	if size, err = strconv.ParseInt(v, 10, 64); err != nil || size <= 0 {
		return 0, 0, fmt.Errorf("%s=%q is not a number of bytes above 0", cacheLimitEnv, v)
	}
	log.Warn("the cache limit comes from the environment, not from the config: this is for tests", "env", cacheLimitEnv,
		"bytes", size)
	return size, 0, nil
}

const unmountWait = time.Second

func stopGrace(log *slog.Logger) (time.Duration, error) {
	grace := filesystem.StopGrace
	v := os.Getenv(stopGraceEnv)
	if v == "" {
		return grace, nil
	}
	grace, err := time.ParseDuration(v)
	if err != nil || grace < 0 {
		return 0, fmt.Errorf("%s=%q is not a time to wait", stopGraceEnv, v)
	}
	log.Warn("the time a stop waits for the operations under way comes from the environment: this is for tests", "env",
		stopGraceEnv, "grace", grace)
	return grace, nil
}

const ownAppEnv = "FASTGD_OWN_APP"

const appHeader = "X-Emulator-App"

func OwnApp(cfg *config.Config) bool {
	if cfg.ClientIDFile == os.DevNull {
		return os.Getenv(ownAppEnv) != ""
	}
	return cfg.ClientIDFile != ""
}

func emulatorLink() *drivelink.Link {
	var h http.Header
	if app := os.Getenv(ownAppEnv); app != "" {
		h = http.Header{appHeader: {app}}
	}
	return drivelink.New(drivelink.Options{Header: h})
}
