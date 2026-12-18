package durable

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
)

func WriteFile(path string, data []byte) error {
	return Write(path, true, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

func CreateFile(path string, data []byte) error {
	return Write(path, false, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

func Write(path string, replace bool, fill func(io.Writer) error) error {
	return write(osFiles{}, path, replace, fill)
}

type files interface {
	CreateTemp(dir, pattern string) (file, error)
	Open(name string) (file, error)
	Rename(from, to string) error
	Link(from, to string) error
	Remove(name string) error
}

type file interface {
	io.Writer
	Name() string
	Sync() error
	Close() error
}

func write(fsys files, path string, replace bool, fill func(io.Writer) error) (err error) {
	dir := filepath.Dir(path)

	tmp, err := fsys.CreateTemp(dir, filepath.Base(path)+".new*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if err != nil {
			_ = fsys.Remove(name)
		}
	}()
	err = fill(tmp)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if replace {
		err = fsys.Rename(name, path)
	} else {

		err = fsys.Link(name, path)
		if err == nil {
			_ = fsys.Remove(name)
		}
	}
	if err != nil {
		return err
	}
	return syncDir(fsys, dir)
}

func syncDir(fsys files, dir string) error {
	d, err := fsys.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

type osFiles struct{}

func (osFiles) CreateTemp(dir, pattern string) (file, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return diskFile{f}, nil
}

func (osFiles) Open(name string) (file, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	return diskFile{f}, nil
}

func (osFiles) Rename(from, to string) error { return os.Rename(from, to) }
func (osFiles) Link(from, to string) error   { return os.Link(from, to) }
func (osFiles) Remove(name string) error     { return os.Remove(name) }

type diskFile struct{ *os.File }

func (f diskFile) Write(b []byte) (int, error) { return diskio.Write(f.File, b, diskio.Background) }
func (f diskFile) Sync() error                 { return diskio.Sync(f.File, diskio.Background) }
