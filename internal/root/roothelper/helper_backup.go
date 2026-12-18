package roothelper

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

const (
	backupList = "list"
	backupSum  = "sum"
	backupPut  = "put"
)

type LocalEntry struct {
	Rel  string `json:"rel"`
	Dir  bool   `json:"dir,omitempty"`
	Link bool   `json:"link,omitempty"`
	Size int64  `json:"size,omitempty"`

	Mtime int64 `json:"mtime,omitempty"`

	Ctime int64  `json:"ctime,omitempty"`
	Ino   uint64 `json:"ino,omitempty"`

	Skipped bool `json:"skipped,omitempty"`
}

func (h *helper) backupStep(req copyRequest) (reply, error) {
	if h.owner <= 0 {
		return reply{}, errors.New("the helper copies for no owner: the config names a user other than root")
	}
	if _, err := cleanRel(req.Rel); err != nil {
		return reply{}, err
	}
	mp, err := h.mountOf(req.Source)
	if err != nil {
		return reply{}, err
	}
	h.mountPoint = mp
	root, err := h.openBackupRoot(req.Root, h.approvedFor(req.Root, req.Op))
	if err != nil {
		return reply{}, err
	}
	defer root.close()
	switch req.Op {
	case backupList:
		entries, err := root.list()
		return reply{Entries: entries}, err
	case backupSum:
		sum, err := root.sum(req.Rel)
		return reply{MD5: sum}, err
	case backupPut:
		p, sum, err := root.put(h, req)
		return reply{Path: p, MD5: sum}, err
	}
	return reply{}, fmt.Errorf("unknown step of a backup %q", req.Op)
}

func (h *helper) openBackupRoot(target string, unapproved error) (copyRoot, error) {
	if unapproved != nil {
		return copyRoot{}, unapproved
	}
	r, above, err := h.openCopyPlace(target)
	if err != nil {
		return copyRoot{}, err
	}
	defer closeFD(above)
	fd, err := openRootDir(above, filepath.Base(target))
	if err != nil {
		return copyRoot{}, fmt.Errorf("%s: a backup is of a folder that is there: %w", target, placeErr(err))
	}
	if err := r.ownDirFD(fd); err != nil || h.isOurs(target) {
		closeFD(fd)
		return copyRoot{}, fmt.Errorf("%s: %w: a backup is of a folder of the owner of the mount, uid %d",
			target, folderlist.ErrPlaceTaken, h.owner)
	}
	r.fd = fd
	return r, nil
}

func (r copyRoot) list() ([]LocalEntry, error) {
	var out []LocalEntry
	err := r.listDir(r.fd, "", &out)
	return out, err
}

func (r copyRoot) listDir(dir int, rel string, out *[]LocalEntry) error {
	fd, err := unix.Dup(dir)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), rel)
	defer f.Close()
	names, err := f.Readdirnames(-1)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := r.listEntry(dir, name, path.Join(rel, name), out); err != nil {
			return err
		}
	}
	return nil
}

func (r copyRoot) listEntry(dir int, name, p string, out *[]LocalEntry) error {
	pulseOf(r).beat()
	var st unix.Stat_t
	if unix.Fstatat(dir, name, &st, unix.AT_SYMLINK_NOFOLLOW) != nil || int(st.Uid) != r.uid {
		*out = append(*out, LocalEntry{Rel: p, Skipped: true})
		return nil
	}
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFLNK:
		*out = append(*out, LocalEntry{Rel: p, Link: true})
	case unix.S_IFREG:
		*out = append(*out, LocalEntry{Rel: p, Size: st.Size, Mtime: st.Mtim.Nano(), Ctime: st.Ctim.Nano(), Ino: st.Ino})
	case unix.S_IFDIR:
		sub, err := at(dir, name, unix.O_RDONLY|unix.O_DIRECTORY)
		if err != nil {
			*out = append(*out, LocalEntry{Rel: p, Skipped: true})
			return nil
		}
		defer closeFD(sub)
		*out = append(*out, LocalEntry{Rel: p, Dir: true})
		return r.listDir(sub, p, out)
	default:
		*out = append(*out, LocalEntry{Rel: p, Skipped: true})
	}
	return nil
}

func (r copyRoot) sum(rel string) (string, error) {
	f, err := r.openOwnFile(r.fd, rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, pulsing{f, pulseOf(r)}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
