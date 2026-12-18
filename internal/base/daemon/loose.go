package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

const (
	othersWrite fs.FileMode = 0o022
	othersRead  fs.FileMode = 0o077
)

func warnLoose(cfg *config.Config, daemon []uint32, log *slog.Logger) {
	rooted := append([]uint32{0}, daemon...)
	for _, f := range []struct {
		path   string
		owners []uint32
		loose  fs.FileMode
	}{
		{cfg.File, rooted, othersWrite},
		{filepath.Join(cfg.CacheDir, folderlist.ListFile), daemon, othersWrite},
		{cfg.ClientIDFile, rooted, othersWrite},
		{cfg.TokenFile, rooted, othersRead},
	} {
		if err := looseFile(f.path, f.owners, f.loose); err != nil {
			log.Warn("a file the daemon trusts is open to other users", "file", f.path, "err", err)
		}
	}
}

func daemonUsers(cfg *config.Config, runAs string) ([]uint32, error) {
	if runAs == "" {
		return []uint32{cfg.UID}, nil
	}
	uid, err := userUID(runAs)
	if err != nil {
		return nil, err
	}
	return []uint32{cfg.UID, uid}, nil
}

func userUID(name string) (uint32, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, err
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(uid), nil
}

func looseFile(path string, owners []uint32, loose fs.FileMode) error {
	if path == "" || path == os.DevNull {
		return nil
	}
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return errors.New("a symbolic link")
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("no owner")
	}
	if !slices.Contains(owners, st.Uid) {
		return fmt.Errorf("owned by uid %d", st.Uid)
	}
	if m := fi.Mode().Perm() & loose; m != 0 {
		return fmt.Errorf("mode %#o", fi.Mode().Perm())
	}
	return nil
}
