package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	systemd "github.com/coreos/go-systemd/v22/daemon"
	"github.com/hanwen/go-fuse/v2/fuse"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/fuseserver"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

const driveURLEnv = "FASTGD_DRIVE_URL"

const cacheLimitEnv = "FASTGD_CACHE_LIMIT"

const stopGraceEnv = "FASTGD_STOP_GRACE"

func Run(cfg *config.Config, runAs string) error {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	priv, lock, done, err := startSignedIn(ctx, cfg, runAs, log)
	if done || err != nil {
		return err
	}
	defer lock.Close()

	cl, env, err := signedInClient(ctx, cfg, log)
	if err != nil {
		return err
	}
	cfg.MountPoint, err = mountFolder(ctx, cfg, signin.AskEmail(cl), env.leastBackoff, env.clock.After, log)
	if err != nil {
		return err
	}
	vol := mounterOf(priv, log)
	if err := vol.prepare(cfg.MountPoint); err != nil {
		return err
	}
	opt := filesystem.Options{
		CacheDir: cfg.CacheDir, Drive: cl, UID: cfg.UID, GID: cfg.GID, Log: log, Clock: env.clock,
		FileMode: cfg.FileMode, DirMode: cfg.DirMode, ReadOnly: !cfg.Write,
		CacheSize: env.size, TransferTime: cfg.TransferTime, PrefetchShare: cfg.PrefetchShare,
		Seal: encryption.Access{Key: priv.seal, KeyErr: priv.sealErr, OwnApp: OwnApp(cfg)},
	}
	opt.Fault = env.shelveFault
	opt.Room.MinLimit = env.least
	opt.Tune.PollEvery, opt.Tune.LeastBackoff, opt.Tune.ResealSpread = env.pollEvery, env.leastBackoff,
		env.resealSpread

	fsys, q, err := openCore(ctx, opt, func(ctx context.Context) error {
		_, err := cl.Account(ctx)
		return err
	}, log)
	if err != nil && ctx.Err() != nil {

		log.Info("stopped before the mount was up", "err", err)
		return nil
	}
	if err != nil {
		return err
	}
	bm := openBinds(cfg, priv, env, q, log)
	srv, err := vol.mount(cfg.MountPoint, fsys)
	if err != nil {
		return errors.Join(err, fsys.Close())
	}
	log.Info("mounted", "at", cfg.MountPoint, "writes", cfg.Write)
	m := &mounted{cfg: cfg, log: log, clock: opt.Clock, fsys: fsys, srv: srv, vol: vol, grace: env.grace, binds: bm}
	m.unbind = watchBinds(bm, fsys, log)
	return serveMounted(ctx.Done(), m)
}

type mounted struct {
	cfg   *config.Config
	log   *slog.Logger
	clock clock.Clock
	fsys  *filesystem.FS
	srv   *fuse.Server
	vol   mounter

	grace time.Duration
	binds *linkedfolders.Manager

	unbind func()

	served chan struct{}

	stopControl func()

	stopCore  func()
	closeCore func() error
}

func serveMounted(stopped <-chan struct{}, m *mounted) error {
	fuseserver.Tell(m.srv, m.fsys.KernelView())

	background, stopBackground := context.WithCancel(context.Background())
	var ran sync.WaitGroup
	ran.Go(func() { m.fsys.Run(background) })

	stopControl, err := mountcommands.Serve(mountcommands.Socket(m.cfg.CacheDir), m.fsys, m.binds, m.log)
	if err != nil {
		m.log.Warn("the control socket is not open: the sync command will find no daemon", "err", err)
		stopControl = func() {}
	}
	defer stopControl()
	m.stopControl = stopControl
	m.stopCore = func() {
		stopControl()
		stopBackground()
		ran.Wait()
	}
	m.closeCore = func() error { m.stopCore(); return m.fsys.Close() }

	notifySystemd(m.log, systemd.SdNotifyReady)

	m.served = make(chan struct{})
	go func() {
		m.srv.Wait()
		close(m.served)
	}()
	if ended, err := m.endedEarly(stopped); ended {
		return err
	}
	return m.shutDown()
}

func (m *mounted) endedEarly(stopped <-chan struct{}) (bool, error) {
	select {
	case <-m.served:

		m.unbind()
		return true, errors.Join(errors.New("the mount was taken down from outside"), m.closeCore())
	case <-m.fsys.Distrusted():

		m.unbind()
		m.vol.unmount(m.srv, m.cfg.MountPoint)
		return true, errors.Join(recovery.ErrUntrusted, m.closeCore())
	case <-stopped:
		return false, nil
	}
}

func (m *mounted) shutDown() error {
	m.log.Info("unmounting")
	notifySystemd(m.log, systemd.SdNotifyStopping)
	m.unbind()
	m.vol.unmount(m.srv, m.cfg.MountPoint)

	m.stopControl()
	if !m.fsys.Drain(m.grace) {
		m.log.Warn("operations were still under way when the time to stop ran out: they go on at the next start",
			"waited", m.grace)
	}
	select {
	case <-m.served:
		m.log.Info("unmounted")
		return m.closeCore()
	case <-m.clock.After(unmountWait):

		m.stopCore()
		m.log.Warn("files still open on the detached mount, exiting")
		return nil
	}
}

func driveClient(ctx context.Context, cfg *config.Config, log *slog.Logger) (*driveapi.Client, error) {
	speed := driveapi.Speed{Download: cfg.MaxDownloadSpeed, Upload: cfg.MaxUploadSpeed}
	u, ro := driveURL(cfg), !cfg.Write
	if tokenless(cfg) {

		return driveapi.New(ctx, driveapi.Options{BaseURL: u, Link: emulatorLink(), Speed: speed, Log: log, ReadOnly: ro})
	}
	link := drivelink.New(drivelink.Options{})
	hc, err := signin.HTTPClient(ctx, cfg.ClientIDFile, cfg.TokenFile, link, log)
	if err != nil {
		return nil, err
	}
	return driveapi.New(ctx, driveapi.Options{BaseURL: u, Link: link, HTTPClient: hc, Speed: speed, Log: log,
		ReadOnly: ro})
}

func prepareMountPoint(dir string, log *slog.Logger) error {
	types, err := mounttable.At(dir)
	if err != nil {
		return err
	}
	if len(types) == 0 {
		return makeMountFolder(dir)
	}
	_, err = os.ReadDir(dir)
	switch {
	case err == nil:
		return fmt.Errorf("%s is already mounted (%s)", dir, types[len(types)-1])
	case errors.Is(err, syscall.ENOTCONN):
		log.Warn("clearing the dead mount of a previous run", "at", dir)
		return detach(dir)
	}
	return err
}

func unmount(srv *fuse.Server, dir string, log *slog.Logger) {
	err := fuseserver.Unmount(dir, false)
	if err == nil {
		srv.Wait()
		return
	}
	log.Warn("mount is busy, detaching it", "err", err)
	if err := detach(dir); err != nil {
		log.Error("detach mount", "at", dir, "err", err)
	}
}

func detach(dir string) error {
	err := syscall.Unmount(dir, syscall.MNT_DETACH)
	if err == nil {
		return nil
	}

	if ferr := fuseserver.Unmount(dir, true); ferr != nil {
		return fmt.Errorf("umount: %w; %w", err, ferr)
	}
	return nil
}
