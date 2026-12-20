package stored

import (
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/shownnames"
)

type Item struct {
	Ino     Ino
	ID      string
	Kind    drivekinds.Kind
	Mime    string
	Name    string
	Parent  string
	Trashed bool
	Size    int64

	MD5     string
	Version int64
	Rev     string
	Mtime   time.Time
	Ctime   time.Time

	ShortcutTarget string

	RExists bool

	Dirty bool

	RMD5     string
	RVersion int64

	MetaDirty bool
	RName     string
	RParent   string
	RTrashed  bool
	RMtime    time.Time

	Gen int64

	UploadAfter time.Time

	Denied drivekinds.Denied

	Base int64

	BaseTail bool

	CreateTried bool

	Lost bool

	Service bool

	Shared bool

	SealSize int64
	OpenMD5  string

	NotMine bool

	SealedFolder bool

	ResealOnly bool

	ShownAs string
}

type Entry struct {
	Item

	Display string

	Link string
}

func (it Item) ContentMD5() string {
	if it.SealSize > 0 {
		return it.OpenMD5
	}
	return it.MD5
}

func (it Item) HiddenItself() string {
	switch {
	case it.Trashed:
		return "is in the trash"
	case it.Parent == "":
		return "lies in no folder"
	case !drivekinds.IsListed(it.Kind):
		return "is of a kind the mount does not list"
	}
	return ""
}

func (it Item) Telling(what string) string { return fmt.Sprintf("%q (%s) %s", it.Name, it.ID, what) }

func (it Item) GroupName() string { return shownnames.Group(it.FullName()) }

func (it Item) FullName() string { return shownnames.Shown(it.Name) + drivekinds.LinkExt(it.Mime) }

func DriveNameOf(it Item, display string) string {
	if ext := drivekinds.LinkExt(it.Mime); ext != "" && drivekinds.HasExt(display, ext) {
		display = display[:len(display)-len(ext)]
	}
	return shownnames.DriveName(display)
}
