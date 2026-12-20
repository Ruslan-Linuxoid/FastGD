package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

func mountFolder(ctx context.Context, cfg *config.Config, ask func(context.Context) (string, error),
	least time.Duration, after func(time.Duration) <-chan time.Time, log *slog.Logger,
) (string, error) {
	email, err := signin.ReadEmail(cfg.TokenFile)
	if err != nil {
		return "", err
	}
	if email == "" {
		err = driveerrors.UntilBack(ctx, least, after, func(tries int, pause time.Duration, err error) {
			log.Warn("the email of the account waits for the network", "try", tries, "wait", pause, "err", err)
		}, func() (err error) {
			email, err = ask(ctx)
			return err
		})
		if err != nil {
			return "", fmt.Errorf("the email of the account names the mount folder, and neither %s beside the token "+
				"holds it nor Drive tells it: %w; the first start needs the network", signin.EmailFile(cfg.TokenFile), err)
		}
		if err := checkEmail(email); err != nil {
			return "", err
		}
		if err := signin.SaveEmail(cfg.TokenFile, email); err != nil {
			log.Warn("the email of the account is not kept: a start without the network will not find it", "err", err)
		}
	}
	if err := checkEmail(email); err != nil {
		return "", err
	}
	dir := config.MountFolder(cfg.MountIn, email)
	if config.Inside(cfg.CacheDir, dir) {
		return "", &config.Error{Key: "cache_dir", Reason: "must not be inside the mount folder " + dir}
	}
	return dir, nil
}

func checkEmail(email string) error {
	if name := config.MountName(email); name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return fmt.Errorf("%q names no mount folder: it is no email of an account", email)
	}
	return nil
}

func makeMountFolder(dir string) error {

	err := os.MkdirAll(dir, 0o755)
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("cannot make the mount folder: %w; make %s and give it to the user the daemon runs as", err,
			dir)
	}
	return err
}
