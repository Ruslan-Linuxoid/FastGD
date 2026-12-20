package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
)

const tokenEvery = time.Second

var ErrNoOwner = errors.New("the config sets no uid and gid, which fastgd writes as it signs in: run fastgd")

func awaitSignIn(ctx context.Context, cfg *config.Config, clk clock.Clock, log *slog.Logger) error {
	told := ""
	for {
		waiting, err := whySignInWaits(cfg)
		if err != nil {
			return err
		}
		if waiting == "" {
			break
		}
		if waiting != told {
			told = waiting
			log.Info(waiting, "token", cfg.TokenFile, "config", cfg.File)
			notifySystemd(log, "STATUS="+waiting)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-clk.After(tokenEvery):
		}
	}
	if told != "" {
		log.Info("signed in", "uid", cfg.UID, "gid", cfg.GID)
		notifySystemd(log, "STATUS=loading the tree from Drive")
	}
	return nil
}

func whySignInWaits(cfg *config.Config) (string, error) {
	_, err := os.Stat(cfg.TokenFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "no sign-in yet: run fastgd", nil
	}
	if err != nil || cfg.HasOwner {
		return "", err
	}
	if cfg.File == "" {
		return "", ErrNoOwner
	}
	fresh, err := config.Load(cfg.File)
	if err != nil {
		return "", fmt.Errorf("the config again, for the owner of the mount: %w", err)
	}
	if !fresh.HasOwner {
		return "no owner of the mount yet: run fastgd", nil
	}
	cfg.UID, cfg.GID, cfg.HasOwner = fresh.UID, fresh.GID, true
	cfg.MountIn = fresh.MountIn
	return "", nil
}

func startSignedIn(ctx context.Context, cfg *config.Config, runAs string, log *slog.Logger) (
	priv privileges, lock *os.File, done bool, err error,
) {
	if !tokenless(cfg) {
		err = awaitSignIn(ctx, cfg, clock.Real{}, log)
		if ctx.Err() != nil {
			log.Info("stopped before the sign-in came")
			return priv, nil, true, nil
		}
		if err != nil {
			return priv, nil, false, err
		}
	}
	priv, lock, err = startLocked(cfg, runAs, log)
	return priv, lock, false, err
}

func signedInClient(ctx context.Context, cfg *config.Config, log *slog.Logger) (*driveapi.Client, overrides, error) {
	env, err := testOverrides(cfg, log)
	if err != nil {
		return nil, env, err
	}
	cl, err := driveClient(ctx, cfg, log)
	return cl, env, err
}

func tokenless(cfg *config.Config) bool {
	return driveURL(cfg) != "" && cfg.ClientIDFile == os.DevNull
}
