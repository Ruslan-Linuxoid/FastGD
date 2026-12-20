//go:build e2e

package e2e

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

const realDriveEnv = "FASTGD_REAL_DRIVE"

const signInToken = "token.json"

func ownSignIn() (giveBack func() error, err error) {
	from := os.Getenv(realDriveEnv)
	if from == "" {
		return func() error { return nil }, nil
	}
	dir, err := os.MkdirTemp("", "fastgd-signin-")
	if err != nil {
		return nil, err
	}
	if err := copySignIn(from, dir); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	if err := os.Setenv(realDriveEnv, dir); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return func() error {
		defer func() { _ = os.RemoveAll(dir) }()
		return giveBackToken(from, dir)
	}, nil
}

func copySignIn(from, dir string) error {
	for _, name := range []string{"client_id.json", signInToken} {
		data, err := os.ReadFile(filepath.Join(from, name))
		if err != nil {
			return err
		}
		to := filepath.Join(dir, name)
		if err := os.WriteFile(to, data, 0o600); err != nil {
			return err
		}
		if err := os.Chown(to, testUID, testGID); err != nil {
			return err
		}
	}
	return os.Chown(dir, testUID, testGID)
}

func giveBackToken(from, dir string) error {
	was, err := os.ReadFile(filepath.Join(from, signInToken))
	if err != nil {
		return err
	}
	now, err := os.ReadFile(filepath.Join(dir, signInToken))
	if err != nil || bytes.Equal(was, now) {
		return err
	}
	return durable.WriteFile(filepath.Join(from, signInToken), now)
}
