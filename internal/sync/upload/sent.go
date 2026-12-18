package upload

import (
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func sentByCreate(it stored.Item, mtime time.Time) stored.Sent {
	return stored.Sent{Name: it.Name, Parent: it.Parent, Mtime: mtime}
}

func sentByContent(it stored.Item, mtime time.Time) stored.Sent {
	return stored.Sent{Name: it.RName, Parent: it.RParent, Trashed: it.RTrashed, Mtime: mtime}
}

func sentBy(it stored.Item, create bool, mtime time.Time) stored.Sent {
	if create {
		return sentByCreate(it, mtime)
	}
	return sentByContent(it, mtime)
}

func sentBySession(it stored.Item, ses stored.Session, create bool) stored.Sent {
	if create {
		return stored.Sent{Name: ses.Name, Parent: ses.Parent, Mtime: ses.Mtime}
	}
	return sentByContent(it, ses.Mtime)
}

func sentByUpdate(u driveapi.MetaUpdate) stored.Sent {
	return stored.Sent{Name: u.Name, Parent: u.NewParent, Trashed: u.Trashed, Mtime: u.Modified}
}

const (
	EmptyIdle = 10 * time.Minute
)
