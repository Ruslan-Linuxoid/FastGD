//go:build coverflush

package main

import (
	"os"
	"runtime/coverage"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

const coverEvery = 200 * time.Millisecond

func init() {
	dir := os.Getenv("GOCOVERDIR")
	if dir == "" {
		return
	}
	go func() {
		for range (clock.Real{}).NewTicker(coverEvery).C() {
			_ = coverage.WriteCountersDir(dir)
		}
	}()
}
