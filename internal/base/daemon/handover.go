package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

type Owner struct {
	UID, GID uint32
	Home     string
}

const MountInName = "fastgd"

func TakeSignIn(cfgPath, from string, o Owner) (*config.Config, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, err
	}
	if !cfg.HasOwner {
		if cfg, err = writeOwner(cfg, o); err != nil {
			return nil, err
		}
	}
	dir, err := os.Stat(filepath.Dir(cfg.TokenFile))
	if err != nil {
		return nil, fmt.Errorf("the folder of the token file: %w", err)
	}

	st := dir.Sys().(*syscall.Stat_t)
	email := signin.EmailFile(cfg.TokenFile)
	err = placeFile(signin.EmailFile(from), email, st.Uid, st.Gid)
	if errors.Is(err, fs.ErrNotExist) {
		err = os.Remove(email)
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if err != nil {
		return nil, err
	}
	return cfg, placeFile(from, cfg.TokenFile, st.Uid, st.Gid)
}

func writeOwner(cfg *config.Config, o Owner) (*config.Config, error) {
	data, err := os.ReadFile(cfg.File)
	if err != nil {
		return nil, err
	}
	text, err := config.WithOwner(string(data), o.UID, o.GID, filepath.Join(o.Home, MountInName))
	if err != nil {
		return nil, fmt.Errorf("the config with its owner: %w", err)
	}
	fi, err := os.Stat(cfg.File)
	if err != nil {
		return nil, err
	}
	if err := replaceFile(cfg.File, []byte(text), fi.Mode().Perm(), -1, -1); err != nil {
		return nil, err
	}
	return config.Load(cfg.File)
}

const signInMode = 0o600

func placeFile(src, dst string, uid, gid uint32) error {

	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return replaceFile(dst, data, signInMode, int(uid), int(gid))
}

func replaceFile(path string, data []byte, mode fs.FileMode, uid, gid int) error {
	return durable.WriteOwned(path, data, mode, uid, gid)
}

func EmailOf(token string) string {
	email, err := signin.ReadEmail(token)
	if err != nil {
		return ""
	}
	return email
}

func EmailFile(token string) string { return signin.EmailFile(token) }
