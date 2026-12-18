package drivekinds

import (
	"slices"
	"strings"
)

type Kind int

const (
	KindFile Kind = 0
	KindDir  Kind = 1

	KindHidden Kind = 2

	KindShortcut Kind = 3

	KindDoc Kind = 4
)

func Listed() []Kind { return []Kind{KindFile, KindDir, KindShortcut, KindDoc} }

type linkType struct {
	ext string

	open string
}

var linkTypes = map[string]linkType{
	GooglePrefix + "document":     {".gdoc", "https://docs.google.com/document/d/"},
	GooglePrefix + "spreadsheet":  {".gsheet", "https://docs.google.com/spreadsheets/d/"},
	GooglePrefix + "presentation": {".gslides", "https://docs.google.com/presentation/d/"},
	GooglePrefix + "drawing":      {".gdraw", "https://docs.google.com/drawings/d/"},
	GooglePrefix + "form":         {ext: ".gform"},
	GooglePrefix + "site":         {ext: ".gsite"},
	GooglePrefix + "map":          {ext: ".gmap"},
	GooglePrefix + "script":       {ext: ".gscript"},
	GooglePrefix + "jam":          {ext: ".gjam"},
}

var otherLink = linkType{ext: ".glink"}

func linkTypeOf(mime string) linkType {
	t, known := linkTypes[mime]
	switch {
	case known:
		return t
	case mime == MimeFolder || mime == MimeShortcut || !strings.HasPrefix(mime, GooglePrefix):
		return linkType{}
	}
	return otherLink
}

func OpenURL(mime, id string) (string, bool) {
	base := linkTypeOf(mime).open
	if base == "" {
		return "", false
	}
	return base + id, true
}

func LinkExt(mime string) string { return linkTypeOf(mime).ext }

func IsLinkName(name string) bool {
	for _, t := range linkTypes {
		if HasExt(name, t.ext) {
			return true
		}
	}
	return HasExt(name, otherLink.ext)
}

func HasExt(name, ext string) bool {
	return len(name) > len(ext) && strings.EqualFold(name[len(name)-len(ext):], ext)
}

func IsListed(k Kind) bool { return slices.Contains(Listed(), k) }

const (
	MimeFolder   = "application/vnd.google-apps.folder"
	MimeShortcut = "application/vnd.google-apps.shortcut"
	GooglePrefix = "application/vnd.google-apps."
)

func KindOf(mime string) Kind {
	switch {
	case mime == MimeFolder:
		return KindDir
	case mime == MimeShortcut:
		return KindShortcut
	case linkTypeOf(mime).ext != "":
		return KindDoc
	}
	return KindFile
}

type Denied uint8

const (
	DenyModify Denied = 1 << iota
	DenyTrash
	DenyRename
	DenyMove
	DenyAddChildren
	DenyRemoveChildren
	DenyDownload
	DenyOutOfDrive
)

func (d Denied) Has(r Denied) bool { return d&r == r }

func LinkShown(target Kind, shown, inTarget func() bool) bool {
	return target != KindShortcut && shown() && !inTarget()
}
