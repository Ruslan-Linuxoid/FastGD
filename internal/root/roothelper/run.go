package roothelper

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/volume"
)

func RunHelper(log *slog.Logger, mountIn string, owner, ownerGroup int, daemon [2]int, placesPath string,
	modes [2]uint32, fault func(string) error, binds, copies, watches io.ReadWriter, volumes *os.File,
) error {
	signal.Ignore(syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	if err := rootfiles.TrimApprovals(placesPath, log); err != nil {

		log.Warn("the approvals no change of mode is under way for are not looked at", "err", err)
	}
	hs := helpersOf(log, mountIn, owner, ownerGroup, placesPath, modes)
	for _, h := range hs {
		h.fault = fault
	}
	vol := &volume.Root{MountIn: filepath.Clean(mountIn), Owner: owner, Group: ownerGroup, DirMode: modes[1],
		DaemonUID: daemon[0], DaemonGID: daemon[1], Log: log}
	serves := []func() error{
		func() error { return hs[0].serve(binds) },
		func() error { return hs[1].serve(copies) },
		func() error { return hs[2].serveWatch(watches) },
		func() error { return vol.Serve(volumes) },
	}
	errs := make(chan error, len(serves))
	for _, serve := range serves {
		go func() { errs <- serve() }()
	}
	var all error
	for range serves {
		all = errors.Join(all, <-errs)
	}
	return all
}

func helpersOf(log *slog.Logger, mountIn string, owner, ownerGroup int, placesPath string, modes [2]uint32) [3]*helper {
	var hs [3]*helper
	binding := &mountcheck.Bindings{}
	for i := range hs {
		hs[i] = &helper{
			log:        log,
			pulseEvery: PulseEvery,
			mountIn:    filepath.Clean(mountIn),
			sys:        linux{},
			fileMode:   modes[0], dirMode: modes[1],
			owner: owner, ownerGroup: ownerGroup,
			places: rootfiles.Places{Path: placesPath}, placesPath: placesPath,
			binding: binding,
		}
	}
	return hs
}
