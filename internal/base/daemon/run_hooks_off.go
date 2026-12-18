//go:build !testhooks

package daemon

import (
	"log/slog"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func testFault(*slog.Logger) (func(string) error, error) { return nil, nil }

func helperOut() (*os.File, error) { return os.Stderr, nil }

func driveURL(cfg *config.Config) string { return releaseDriveURL(cfg) }

func testClock(*slog.Logger) (clock.Clock, error) { return clock.Real{}, nil }
