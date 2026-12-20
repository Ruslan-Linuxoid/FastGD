package daemon

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"log/slog"
	"os"
	"os/user"
	"strconv"
	"sync"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/volume"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

const HelperCommand = "bind-helper"

const modeBits = 0o7777

func Helper(args []string) error {
	fl := flag.NewFlagSet(HelperCommand, flag.ContinueOnError)
	mountIn := fl.String("mount-in", "", "the folder the mount folders of the daemon are in")
	uid := fl.Int("uid", 0, "the user the copies are written for")
	gid := fl.Int("gid", 0, "the group of the folders a copy makes")
	daemonUID := fl.Int("daemon-uid", 0, "the user the daemon runs as, the user of its volume")
	daemonGID := fl.Int("daemon-gid", 0, "the group the daemon runs as")
	places := fl.String("places", "", "the file of the places root approved")
	fileMode := fl.Uint("file-mode", config.DefaultFileMode, "the mode of the files of a copy")
	dirMode := fl.Uint("dir-mode", config.DefaultDirMode, "the mode of the folders of a copy")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if err := roothelper.KeepHelperCaps(); err != nil {
		return err
	}
	modes := [2]uint32{uint32(*fileMode & modeBits), uint32(*dirMode & modeBits)}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil)).With("from", HelperCommand)
	fault, err := testFault(log)
	if err != nil {
		return err
	}
	return roothelper.RunHelper(log, *mountIn, *uid, *gid, [2]int{*daemonUID, *daemonGID}, *places, modes, fault,
		os.NewFile(roothelper.HelperFD, "daemon"), os.NewFile(roothelper.CopyFD, "copies"),
		os.NewFile(roothelper.WatchFD, "watches"), os.NewFile(volume.FD, "volume"))
}

func startPrivileges(cfg *config.Config, runAs string, log *slog.Logger) (privileges, error) {
	if err := checkFUSE(lookFUSE); err != nil {
		return privileges{}, err
	}

	key, keyErr := encryption.Load(cfg.SealKey)
	if os.Geteuid() == 0 {
		if users, err := daemonUsers(cfg, runAs); err != nil {
			log.Warn("the files the daemon trusts are not checked", "user", runAs, "err", err)
		} else {
			warnLoose(cfg, users, log)
		}
	}
	priv, err := takePrivileges(cfg, runAs, log)
	priv.seal, priv.sealErr = key, keyErr
	return priv, err
}

type privileges struct {
	root bool

	helper *roothelper.Helper

	seal    *encryption.Key
	sealErr error
}

func takePrivileges(cfg *config.Config, runAs string, log *slog.Logger) (privileges, error) {
	if os.Geteuid() != 0 {
		if runAs != "" {
			return privileges{}, fmt.Errorf("--user %s needs a start as root", runAs)
		}
		return privileges{}, nil
	}
	p := privileges{root: true}
	if err := rootfiles.TellOldPlaces(cfg.Places, cfg.PlacesMoved, func() ([]folderlist.Row, error) {
		return folderlist.Load(cfg.CacheDir)
	}, log); err != nil {
		log.Warn("the places of the old list are not told", "err", err)
	}
	u, uid, gid, err := lookUser(runAs)
	if err != nil {
		return privileges{}, err
	}
	if p.helper, err = startHelper(cfg, uid, gid, log); err != nil {
		return privileges{}, err
	}
	if u != nil {
		if err := becomeUser(u, uid, gid); err != nil {
			return privileges{}, err
		}
	}
	return p, nil
}

func startHelper(cfg *config.Config, uid, gid int, log *slog.Logger) (*roothelper.Helper, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	out, err := helperOut()
	if err != nil {
		return nil, err
	}
	if out != os.Stderr {
		defer out.Close()
	}
	return roothelper.StartHelperTo(log, out, self, HelperCommand, "--mount-in", cfg.MountIn,
		"--uid", strconv.FormatUint(uint64(cfg.UID), 10), "--gid", strconv.FormatUint(uint64(cfg.GID), 10),
		"--daemon-uid", strconv.Itoa(uid), "--daemon-gid", strconv.Itoa(gid),
		"--places", cfg.Places, "--file-mode", strconv.FormatUint(uint64(cfg.FileMode), 10),
		"--dir-mode", strconv.FormatUint(uint64(cfg.DirMode), 10))
}

func lookUser(name string) (u *user.User, uid, gid int, err error) {
	if name == "" {
		return nil, 0, 0, nil
	}
	if u, err = user.Lookup(name); err != nil {
		return nil, 0, 0, err
	}
	if uid, err = strconv.Atoi(u.Uid); err != nil {
		return nil, 0, 0, err
	}
	if gid, err = strconv.Atoi(u.Gid); err != nil {
		return nil, 0, 0, err
	}
	return u, uid, gid, nil
}

func becomeUser(u *user.User, uid, gid int) error {
	name := u.Username
	groups, err := userGroups(u)
	if err != nil {
		return err
	}

	if err := errors.Join(syscall.Setgroups(groups), syscall.Setgid(gid), syscall.Setuid(uid)); err != nil {
		return fmt.Errorf("become %s: %w", name, err)
	}
	if os.Geteuid() == 0 || os.Getegid() == 0 && gid != 0 {
		return fmt.Errorf("become %s: root is still held", name)
	}
	return nil
}

func userGroups(u *user.User) ([]int, error) {
	ids, err := u.GroupIds()
	if err != nil {
		return nil, err
	}
	groups := make([]int, 0, len(ids))
	for _, id := range ids {
		g, err := strconv.Atoi(id)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, nil
}

func openBinds(
	cfg *config.Config, p privileges, env overrides, q *actionqueue.Queue, log *slog.Logger,
) *linkedfolders.Manager {
	o := linkedfolders.Options{Dir: cfg.CacheDir, MountPoint: cfg.MountPoint, Root: p.root, Mounts: mounttable.Table{},
		SwitchFault: env.shelveFault, Log: log, Queue: q, CopyEvery: env.copyEvery, Clock: env.clock}
	if p.helper != nil {
		o.Helper, o.Steps, o.Watcher, o.Journal = p.helper, p.helper.Copies(), p.helper.Watches(), p.helper
	}
	return linkedfolders.New(o)
}

func watchBinds(m *linkedfolders.Manager, fsys *filesystem.FS, log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Start(ctx, fsys); err != nil {
		log.Error("bind the folders of the list", "err", err)
	}
	var watched sync.WaitGroup
	watched.Go(func() { m.Watch(ctx) })
	watched.Go(func() { m.CopyWatch(ctx) })
	var once sync.Once
	return func() {
		once.Do(func() {
			cancel()
			watched.Wait()
			m.Stop()
		})
	}
}
