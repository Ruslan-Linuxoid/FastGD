package diskio

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

type Who bool

const (
	Background Who = false

	Program Who = true
)

const slots = 4

var disk = newGate(slots)

func WriteAt(f *os.File, b []byte, off int64, who Who) (int, error) {
	var n int
	err := disk.run(who, func() error {
		var err error
		n, err = f.WriteAt(b, off)
		return err
	})
	return n, err
}

func Write(f *os.File, b []byte, who Who) (int, error) {
	var n int
	err := disk.run(who, func() error {
		var err error
		n, err = f.Write(b)
		return err
	})
	return n, err
}

func Writer(f *os.File, who Who) io.Writer { return writer{f, who} }

type writer struct {
	f   *os.File
	who Who
}

func (w writer) Write(b []byte) (int, error) { return Write(w.f, b, w.who) }

func Sync(f *os.File, who Who) error {
	return disk.sync(f, false, who, func() error { return f.Sync() })
}

func DataSync(f *os.File, who Who) error {
	return disk.sync(f, true, who, func() error { return unix.Fdatasync(int(f.Fd())) })
}

func SyncDir(dir string, who Who) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return Sync(d, who)
}
