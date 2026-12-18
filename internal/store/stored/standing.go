package stored

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

type Standing int

const (
	Broken Standing = iota

	synced

	ToCreate

	toSendContent

	toSendMeta

	GoneUnsent

	GoneInDoubt

	OnlyHere
)

func (s Standing) String() string {
	return [...]string{"broken", "synced", "to create", "to send content", "to send metadata",
		"gone unsent", "gone in doubt", "only here"}[s]
}

func (it Item) Standing() Standing {
	switch {
	case it.broken():
		return Broken
	case it.goneUnsent():

		return GoneUnsent
	case it.LocalOnly():
		return OnlyHere
	case !it.RExists && it.Trashed:
		return GoneInDoubt
	case !it.RExists:
		return ToCreate
	case it.Dirty:
		return toSendContent
	case it.MetaDirty:
		return toSendMeta
	}
	return synced
}

func (it Item) goneUnsent() bool { return !it.RExists && it.Trashed && !it.CreateTried }

func (it Item) broken() bool {
	return it.Dirty && it.Kind != drivekinds.KindFile ||
		it.LocalOnly() && it.RExists ||
		it.Lost && it.Service
}

func (it Item) ContentLocal() bool { return !it.RExists || it.Dirty }

func (it Item) AheadOfDrive() bool { return it.ContentLocal() || it.MetaDirty }

func (it Item) LocalOnly() bool { return it.Lost || it.Service }

func (it Item) Waits() bool { return it.AheadOfDrive() && !it.LocalOnly() }

func (it Item) InDrive() bool { return it.RExists && !it.LocalOnly() }

func (it Item) NeverTried() bool { return !it.RExists && !it.CreateTried }

func (it Item) TrashedHere() bool { return it.Trashed && !it.RTrashed }

func (it Item) RenamedHere() bool {
	return it.MetaDirty && (it.Name != it.RName || it.Parent != it.RParent)
}

func (it Item) MetaAsDrive() bool {
	return it.RExists && it.MetaDirty && it.Name == it.RName && it.Parent == it.RParent &&
		it.Trashed == it.RTrashed && it.Mtime.Equal(it.RMtime)
}

func (it Item) Pending() bool {
	switch it.Standing() {
	case ToCreate, toSendMeta, GoneInDoubt:

		return true
	case synced, GoneUnsent, OnlyHere:
		return false
	case toSendContent:

		return !it.TrashedHere() || it.MetaDirty
	case Broken:

	}
	return true
}
