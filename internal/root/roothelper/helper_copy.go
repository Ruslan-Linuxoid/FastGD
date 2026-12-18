package roothelper

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	copyFile = "file"
	copyDir  = "dir"
	copyMode = "mode"

	copyDel = "del"

	copyCheck = "check"
)

type copyRequest struct {
	Op     string `json:"op"`
	Root   string `json:"root"`
	Rel    string `json:"rel"`
	Source string `json:"source"`

	MD5 string `json:"md5,omitempty"`

	Check bool `json:"check,omitempty"`

	Mtime    int64 `json:"mtime,omitempty"`
	ReadOnly bool  `json:"readOnly,omitempty"`

	Replace bool `json:"replace,omitempty"`

	Dest string `json:"dest,omitempty"`
	Dir  bool   `json:"dir,omitempty"`

	Left *LocalEntry `json:"left,omitempty"`
}

const beneath = unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_XDEV

const (
	writeBits    = 0o222
	copyTempMode = 0o600
)

func (h *helper) copyStep(req copyRequest) (string, *LocalEntry, error) {
	if !slices.Contains(copySteps, req.Op) {
		return "", nil, fmt.Errorf("unknown step of a copy %q", req.Op)
	}
	rel, err := cleanRel(req.Rel)
	if err != nil {
		return "", nil, err
	}
	if h.owner <= 0 {
		return "", nil, errors.New("the helper copies for no owner: the config names a user other than root")
	}
	mp, err := h.mountOf(req.Source)
	if err != nil {
		return "", nil, err
	}
	h.mountPoint = mp
	if err := h.approvedFor(req.Root, req.Op); err != nil {
		return "", nil, err
	}
	root, err := h.openCopyRoot(req.Root)
	if err != nil {
		return "", nil, err
	}
	defer root.close()
	return root.take(h, req, rel)
}

func (r copyRoot) take(h *helper, req copyRequest, rel string) (string, *LocalEntry, error) {
	root := r
	switch req.Op {
	case copyDir:
		fd, err := root.makeDirs(rel)
		if err == nil {
			closeFD(fd)
		}
		return rel, nil, err
	case copyMode:
		return rel, nil, root.setMode(rel, req.ReadOnly)
	case copyDel:
		return rel, nil, root.remove(rel, req.Dir, req.Left, req.MD5)
	case copyFile:
		return root.copyFile(h, req, rel)
	}
	return "", nil, fmt.Errorf("unknown step of a copy %q", req.Op)
}

func cleanRel(rel string) (string, error) {
	clean := path.Clean(rel)
	if rel == "" || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", leaves{fmt.Errorf("%q is no path below the place of a copy", rel)}
	}
	return clean, nil
}

func closeFD(fd int) { _ = unix.Close(fd) }

type copyRoot struct {
	fd, uid, gid      int
	fileMode, dirMode uint32
	name              string

	h *helper
}

func (r copyRoot) close() { closeFD(r.fd) }

func (r copyRoot) openOrMake(dir int, name string) (int, error) {
	const flags = unix.O_RDONLY | unix.O_DIRECTORY
	fd, err := at(dir, name, flags)
	if errors.Is(err, unix.ENOENT) {
		fd, err = r.makeOwned(dir, name, func(dir int, name string) (int, error) { return at(dir, name, flags) })
	}
	if err != nil {
		return -1, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || int(st.Uid) != r.uid {
		closeFD(fd)
		return -1, fmt.Errorf("the folder %s is not of the owner of the mount", name)
	}
	return fd, nil
}

func (r copyRoot) makeOwned(dir int, name string, open func(dir int, name string) (int, error)) (int, error) {
	if err := unix.Mkdirat(dir, name, r.dirMode); err != nil {
		return -1, err
	}
	if err := r.h.at(stepAfterMake + name); err != nil {
		return -1, err
	}
	fd, err := open(dir, name)
	if err != nil {
		return -1, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err == nil && st.Mode&unix.S_IFMT != unix.S_IFDIR {
		err = fmt.Errorf("%s is no folder", name)
	}
	if err == nil {

		err = errors.Join(unix.Fchown(fd, r.uid, r.gid), unix.Fchmod(fd, r.dirMode))
	}
	if err != nil {
		closeFD(fd)

		_ = unix.Unlinkat(dir, name, unix.AT_REMOVEDIR)
		return -1, err
	}
	return fd, nil
}

func at(dir int, rel string, flags uint64) (int, error) {
	fd, err := unix.Openat2(dir, rel, &unix.OpenHow{Flags: flags | unix.O_CLOEXEC | unix.O_NOFOLLOW, Resolve: beneath})
	if errors.Is(err, unix.ELOOP) || errors.Is(err, unix.EXDEV) || errors.Is(err, unix.ENOTDIR) && isLink(dir, rel) {
		return fd, leaves{err}
	}
	return fd, err
}

func isLink(dir int, rel string) bool {
	fd, err := unix.Openat2(dir, rel, &unix.OpenHow{Flags: unix.O_PATH | unix.O_CLOEXEC | unix.O_NOFOLLOW,
		Resolve: beneath})
	if err != nil {
		return false
	}
	defer closeFD(fd)
	var st unix.Stat_t
	return unix.Fstat(fd, &st) == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK
}

func (r copyRoot) makeDirs(rel string) (int, error) {
	cur, err := unix.Dup(r.fd)
	if err != nil || rel == "." {
		return cur, err
	}
	for name := range strings.SplitSeq(rel, "/") {
		next, err := r.openOrMake(cur, name)
		closeFD(cur)
		if err != nil {
			return -1, fmt.Errorf("%s: the folder %s: %w", r.name, rel, err)
		}
		cur = next
	}
	return cur, nil
}

func (r copyRoot) modeOf(readOnly bool) uint32 {
	mode := r.fileMode
	if readOnly {
		mode &^= writeBits
	}
	return mode
}

func (r copyRoot) setMode(rel string, readOnly bool) error {
	f, err := r.openOwnFile(r.fd, rel)
	if err != nil {
		return err
	}
	defer f.Close()
	return unix.Fchmod(int(f.Fd()), r.modeOf(readOnly))
}

func (r copyRoot) ownFile(fd int) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || int(st.Uid) != r.uid {
		return errors.New("not a file of the owner of the mount")
	}
	return nil
}
