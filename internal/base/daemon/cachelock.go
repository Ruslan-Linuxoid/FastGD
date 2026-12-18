package daemon

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func startLocked(cfg *config.Config, runAs string, log *slog.Logger) (privileges, *os.File, error) {
	priv, err := startPrivileges(cfg, runAs, log)
	if err != nil {
		return priv, nil, err
	}
	lock, err := lockCache(cfg.CacheDir)
	return priv, lock, err
}

const lockName = "daemon.lock"

func lockCache(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("lock the cache directory %s: %w", dir, err)
		}
		return nil, busyError(dir)
	}
	if err := writePID(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func writePID(f *os.File) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err := f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	return err
}

func busyError(dir string) error {

	b, err := os.ReadFile(filepath.Join(dir, lockName))
	if pid, perr := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && perr == nil {
		return fmt.Errorf("the cache directory %s is in use by process %d", dir, pid)
	}

	return fmt.Errorf("the cache directory %s is in use by another process", dir)
}
