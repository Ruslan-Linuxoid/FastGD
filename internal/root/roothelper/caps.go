package roothelper

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const capWord = 32

var helperCaps = []uintptr{unix.CAP_SYS_ADMIN, unix.CAP_CHOWN, unix.CAP_FOWNER, unix.CAP_DAC_OVERRIDE,
	unix.CAP_DAC_READ_SEARCH}

func KeepHelperCaps() error {
	last, err := lastCap()
	if err != nil {
		return err
	}
	var keep [2]uint32
	for _, c := range helperCaps {
		keep[c/capWord] |= 1 << (c % capWord)
	}
	if err := dropBounding(last, keep); err != nil {
		return err
	}
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&hdr, &data[0]); err != nil {
		return fmt.Errorf("the rights of the helper: %w", err)
	}

	for i := range data {
		p := data[i].Permitted & keep[i]
		data[i] = unix.CapUserData{Effective: p, Permitted: p}
	}

	if _, _, e := syscall.AllThreadsSyscall(syscall.SYS_CAPSET, uintptr(unsafe.Pointer(&hdr)),
		uintptr(unsafe.Pointer(&data[0])), 0); e != 0 {
		return fmt.Errorf("keep the rights of the helper: %w", e)
	}
	if _, _, e := syscall.AllThreadsSyscall(syscall.SYS_PRCTL, unix.PR_SET_NO_NEW_PRIVS, 1, 0); e != 0 {
		return fmt.Errorf("no new rights: %w", e)
	}
	return nil
}

func dropBounding(last uintptr, keep [2]uint32) error {
	for c := uintptr(0); c <= last; c++ {
		if c < 2*capWord && keep[c/capWord]&(1<<(c%capWord)) != 0 {
			continue
		}
		if _, _, e := syscall.AllThreadsSyscall(syscall.SYS_PRCTL, unix.PR_CAPBSET_DROP, c, 0); e != 0 {
			return fmt.Errorf("drop the right %d of root: %w", c, e)
		}
	}
	return nil
}

func lastCap() (uintptr, error) {
	data, err := os.ReadFile("/proc/sys/kernel/cap_last_cap")
	if err != nil {
		return 0, fmt.Errorf("the rights the kernel knows: %w", err)
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 8)
	return uintptr(n), err
}
