package foldercopy

import (
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func Held(e roothelper.LocalEntry) bool { return e.Link || e.Skipped || unsentPath(e.Rel) }

func unsentPath(rel string) bool {
	for name := range strings.SplitSeq(rel, "/") {
		if drivekinds.LeftOutOfBackup(name) || roothelper.Temp(name) {
			return true
		}
	}
	return false
}
