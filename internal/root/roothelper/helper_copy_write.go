package roothelper

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
)

func (r copyRoot) copyFile(h *helper, req copyRequest, rel string) (string, *LocalEntry, error) {
	dir, name := path.Split(rel)
	dfd, err := r.makeDirs(path.Clean(dir))
	if err != nil {
		return "", nil, err
	}
	defer closeFD(dfd)
	src, err := h.openSourceFile(req.Source)
	if err != nil {
		return "", nil, err
	}
	defer src.Close()
	if req.Replace {
		if err := r.mayReplace(dfd, name); err != nil {
			return "", nil, fmt.Errorf("%s: %s: %w", r.name, rel, err)
		}
	} else {
		kept, free, err := r.freeName(dfd, name, req.MD5, src)
		if err != nil || kept {
			seen, statErr := seenAt(dfd, name, rel)
			return rel, seen, errors.Join(err, statErr)
		}
		name = free
	}
	rel = path.Join(dir, name)
	seen, err := r.place(dfd, name, rel, src, req)
	return rel, seen, err
}

func seenAt(dfd int, name, rel string) (*LocalEntry, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(dfd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, err
	}
	return seenOf(&st, rel), nil
}

func seenOf(st *unix.Stat_t, rel string) *LocalEntry {
	return &LocalEntry{Rel: rel, Size: st.Size, Mtime: st.Mtim.Nano(), Ctime: st.Ctim.Nano(), Ino: st.Ino}
}

func (r copyRoot) mayReplace(dfd int, name string) error {
	fd, err := at(dfd, name, unix.O_PATH)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return err
	}
	defer closeFD(fd)
	return r.ownFile(fd)
}

const copyTemp = ".fastgd-"

var tempNames = regexp.MustCompile(`^\.fastgd-(?:[A-Z2-7]{12}|gone-[0-9]+-[0-9]+)$`)

func Temp(rel string) bool { return tempNames.MatchString(path.Base(rel)) }

var errCopyNotOfDrive = errors.New("the copy read another content than Drive holds")

func (r copyRoot) place(dfd int, name, rel string, src *os.File, req copyRequest) (*LocalEntry, error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	tmp := copyTemp + rand.Text()[:12]
	if err := r.writeFile(dfd, tmp, src, req); err != nil {
		_ = unix.Unlinkat(dfd, tmp, 0)
		return nil, err
	}
	fd, err := at(dfd, tmp, unix.O_PATH)
	if err != nil {
		_ = unix.Unlinkat(dfd, tmp, 0)
		return nil, err
	}
	defer closeFD(fd)
	flags := uint(unix.RENAME_NOREPLACE)
	if req.Replace {
		flags = 0
	}
	if err := unix.Renameat2(dfd, tmp, dfd, name, flags); err != nil {
		_ = unix.Unlinkat(dfd, tmp, 0)
		return nil, fmt.Errorf("%s: %s: %w", r.name, name, err)
	}
	if err := syncFolder(dfd); err != nil {
		return nil, err
	}
	if err := r.h.at(stepAfterRename + name); err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return nil, err
	}
	return seenOf(&st, rel), nil
}

func (r copyRoot) writeFile(dfd int, name string, src *os.File, req copyRequest) error {
	fd, err := unix.Openat(dfd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, copyTempMode)
	if err != nil {
		return err
	}
	dst := os.NewFile(uintptr(fd), name)
	defer dst.Close()
	sum := md5.New()
	to := io.MultiWriter(diskio.Writer(dst, diskio.Background), sum)
	if _, err := io.Copy(to, pulsing{src, pulseOf(r)}); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); req.Check && got != req.MD5 {
		return fmt.Errorf("%s: %s: %w: read %s, want %s", r.name, name, errCopyNotOfDrive, got, req.MD5)
	}
	if err := errors.Join(unix.Fchown(fd, r.uid, r.gid), unix.Fchmod(fd, r.modeOf(req.ReadOnly))); err != nil {
		return err
	}
	if err := r.h.at(stepAfterChmod + name); err != nil {
		return err
	}

	mtime := unix.NsecToTimespec(req.Mtime)
	if err := setTimesFD(fd, mtime); err != nil {
		return err
	}
	if err := diskio.Sync(dst, diskio.Background); err != nil {
		return err
	}
	return dst.Close()
}

func syncFolder(dfd int) error {
	fd, err := unix.Openat(dfd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	d := os.NewFile(uintptr(fd), ".")
	defer d.Close()
	return diskio.Sync(d, diskio.Background)
}

func setTimesFD(fd int, mtime unix.Timespec) error {
	return unix.UtimesNanoAt(unix.AT_FDCWD, "/proc/self/fd/"+strconv.Itoa(fd), []unix.Timespec{mtime, mtime}, 0)
}
