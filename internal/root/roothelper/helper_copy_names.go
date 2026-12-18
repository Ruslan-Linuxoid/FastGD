package roothelper

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

const CompareUpTo = 1 << 20

func (r copyRoot) freeName(dfd int, name, md5 string, src *os.File) (kept bool, free string, err error) {
	if r.sameContent(dfd, name, md5, src) {
		return true, "", nil
	}
	free = name
	for n := 1; ; n++ {
		var st unix.Stat_t
		err := unix.Fstatat(dfd, free, &st, unix.AT_SYMLINK_NOFOLLOW)
		if errors.Is(err, unix.ENOENT) {
			return false, free, nil
		}
		if err != nil {
			return false, "", err
		}
		free = numberedName(name, n)
	}
}

func (r copyRoot) sameContent(dfd int, name, sum string, src *os.File) bool {
	f, err := r.openOwnFile(dfd, name)
	if err != nil {
		return false
	}
	defer f.Close()
	if sum != "" {
		h := md5.New()
		if _, err := io.Copy(h, pulsing{f, pulseOf(r)}); err != nil {
			return false
		}
		return hex.EncodeToString(h.Sum(nil)) == sum
	}
	ours, err := io.ReadAll(io.LimitReader(f, CompareUpTo+1))
	if err != nil || len(ours) > CompareUpTo {
		return false
	}
	theirs, err := io.ReadAll(io.LimitReader(io.NewSectionReader(src, 0, CompareUpTo+1), CompareUpTo+1))
	return err == nil && bytes.Equal(ours, theirs)
}

func numberedName(name string, n int) string {
	ext := filepath.Ext(name)
	if ext == name {
		ext = ""
	}
	return strings.TrimSuffix(name, ext) + " (" + strconv.Itoa(n) + ")" + ext
}

func (h *helper) openSourceFile(source string) (*os.File, error) {
	top, err := h.mountDev()
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil {
		return nil, err
	}
	if !folderlist.Within(resolved, h.mountPoint) {
		return nil, fmt.Errorf("%s is not inside the mount of the daemon at %s", source, h.mountPoint)
	}

	fd, err := unix.Open(resolved, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	f := os.NewFile(uintptr(fd), resolved)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Dev != top || st.Mode&unix.S_IFMT != unix.S_IFREG {
		f.Close()
		return nil, fmt.Errorf("%s is not a file of the mount of the daemon", source)
	}
	return f, nil
}
