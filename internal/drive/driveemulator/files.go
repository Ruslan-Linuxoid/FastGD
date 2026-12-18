package driveemulator

import (
	"slices"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

type File struct {
	Rights
	place
	kept

	ID       string
	Name     string
	MimeType string

	Parents []string

	SharedWithMe bool

	OpenedByLink bool

	OwnedByOther bool

	Trashed  bool
	Content  []byte
	Created  time.Time
	Modified time.Time

	ShortcutTarget string

	CannotModify, CannotTrash, CannotRename bool

	AppProperties map[string]string
}

type Rights struct {
	CannotMove, CannotAddChildren, CannotRemoveChildren bool

	CannotMoveWithinDrive bool

	CannotMoveOutOfDrive bool

	RightsLeftOut []string

	CannotDownload bool

	CannotReadRevisions bool

	Abusive, NotMine bool
}

type place struct {
	DriveID string

	driveRoot bool
}

type kept struct {
	Version int64

	HeadRevision string

	md5 string
}

func (f *File) abuseRefused(ack bool) bool { return f.Abusive && (!ack || f.NotMine) }

func (f *File) isGoogleType() bool { return strings.HasPrefix(f.MimeType, googlePrefix) }

func (e *Emulator) Put(f File) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if f.ID == "" {
		f.ID = e.Items.newID()
	}
	now := e.Items.now()
	if f.Version == 0 {
		f.Version = 1
	}
	if f.Created.IsZero() {
		f.Created = now
	}
	if f.Modified.IsZero() {
		f.Modified = f.Created
	}
	f.Parents = append([]string(nil), f.Parents...)
	if f.DriveID == "" {
		f.DriveID = e.Items.driveOf(f.Parents)
	}
	f.Content = append([]byte(nil), f.Content...)
	f.md5 = md5Hex(f.Content)
	e.Items.revise(&f)
	if _, ok := e.files[f.ID]; !ok {
		e.order = append(e.order, f.ID)
	}
	e.files[f.ID] = &f
	e.changes = append(e.changes, change{id: f.ID})
	return f.ID
}

func (e *Emulator) Get(id string) (File, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	f, ok := e.files[id]
	if !ok {
		return File{}, false
	}
	return f.clone(), true
}

func (f *File) clone() File {
	c := f.bare()
	c.Content = slices.Clone(f.Content)
	return c
}

func (f *File) bare() File {
	c := *f
	c.Parents = slices.Clone(f.Parents)
	return c
}

func (e *items) trashed(f *File) bool {
	for seen := 0; f != nil && seen < drivekinds.WalkDepth; seen++ {
		if f.Trashed {
			return true
		}
		if len(f.Parents) == 0 {
			return false
		}
		f = e.files[f.Parents[0]]
	}
	return false
}
