package watch

import (
	"encoding/binary"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

func (w *watcher) reading(host Host, paths pathLook) (func(), error) {
	wake, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("eventfd: %w", err)
	}
	done, quit, checked := make(chan struct{}), make(chan struct{}), make(chan struct{})
	w.table.check = make(chan struct{}, 1)
	go func() {
		defer close(done)
		w.read(host, wake)
	}()
	go func() {
		defer close(checked)
		w.checkMounts(host, quit, paths)
	}()
	return func() {
		var one [8]byte
		binary.NativeEndian.PutUint64(one[:], 1)
		_, _ = unix.Write(wake, one[:])
		<-done
		close(quit)
		<-checked
		closeFD(wake)
		closeFD(w.ifd)
		w.table.close()
	}, nil
}

func (w *watcher) read(host Host, wake int) {
	buf := make([]byte, eventsRead)

	fds := []unix.PollFd{{Fd: int32(w.ifd), Events: unix.POLLIN}, {Fd: int32(wake), Events: unix.POLLIN},
		{Fd: int32(w.table.fd), Events: w.table.events}}
	for {
		if _, err := unix.Poll(fds, -1); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return
		}
		if fds[1].Revents != 0 {
			return
		}
		if fds[2].Revents != 0 {
			w.table.changed()
		}
		n, err := unix.Read(w.ifd, buf)
		if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
			continue
		}
		if err != nil {
			return
		}
		w.take(host, buf[:n])
	}
}

func (w *watcher) take(host Host, buf []byte) {
	for off := 0; off+unix.SizeofInotifyEvent <= len(buf); {
		wd := int(int32(binary.NativeEndian.Uint32(buf[off:])))
		mask := binary.NativeEndian.Uint32(buf[off+4:])
		size := int(binary.NativeEndian.Uint32(buf[off+12:]))
		end := off + unix.SizeofInotifyEvent + size
		if end > len(buf) {
			return
		}
		w.event(host, wd, mask, string(trimNUL(buf[off+unix.SizeofInotifyEvent:end])))
		off = end
	}
}
