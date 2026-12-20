package foldercopy

import (
	"crypto/md5"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type seen struct {
	Size  int64  `json:"size,omitempty"`
	Mtime int64  `json:"mtime,omitempty"`
	Ctime int64  `json:"ctime,omitempty"`
	Ino   uint64 `json:"ino,omitempty"`
}

func seenOf(e roothelper.LocalEntry) seen {
	return seen{Size: e.Size, Mtime: e.Mtime, Ctime: e.Ctime, Ino: e.Ino}
}

func (s seen) same(e roothelper.LocalEntry) bool { return s == seenOf(e) }

func (k kept) untouched(e roothelper.LocalEntry) bool {
	return k.Mtime != 0 && k.Size == e.Size && k.Mtime == e.Mtime
}

func (k kept) leftAt(e roothelper.LocalEntry, want string, sum func() (string, error)) bool {
	if k.same(e) {
		return true
	}
	if k.Mtime != 0 && (k.Size != e.Size || k.Mtime != e.Mtime) || want == "" {
		return false
	}
	got, err := sum()
	return err == nil && got == want
}

func (k kept) takenOff(e roothelper.LocalEntry, want func() string, sum func() (string, error)) bool {
	if k.Mtime != 0 && (k.Size != e.Size || k.Mtime != e.Mtime) {
		return false
	}
	md5 := want()
	if md5 == "" {
		return false
	}
	got, err := sum()
	return err == nil && got == md5
}

func (k kept) md5Of() string {
	if len(k.Content) != md5.Size*2 || strings.Trim(k.Content, "0123456789abcdef") != "" {
		return ""
	}
	return k.Content
}
