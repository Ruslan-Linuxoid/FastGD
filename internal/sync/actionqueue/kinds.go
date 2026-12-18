package actionqueue

type Kind uint8

const (
	Read Kind = iota + 1

	Write

	Name

	FirstWrite

	Download

	Check

	Evict

	Invalidate

	Upload

	Record

	Poll

	Apply

	ReadAnew

	Purge

	Conflict

	SealMark

	Reseal

	MountChange

	MountList

	Tick

	CopyPass

	ToStream

	Quota

	kinds
)

const (
	leaseOpen Kind = kinds + iota
	leaseSending

	allKinds
)

type weight uint8

const (
	light weight = iota
	medium
	heavy
)

var weights = func() [allKinds]weight {
	var w [allKinds]weight
	for k := range w {
		w[k] = heavy
	}
	for _, k := range []Kind{Read, Write, Name, Evict, Invalidate, Record, MountList, leaseOpen, leaseSending} {
		w[k] = light
	}
	w[Check], w[Apply] = medium, medium
	return w
}()

type resource uint8

const (
	noResource resource = iota

	uploads

	helper

	resources
)

var limits = [resources]int{uploads: 4, helper: 1}

func resourceOf(k Kind) resource {
	switch k {
	case Upload:
		return uploads
	case MountChange, Tick, CopyPass, ToStream:
		return helper
	}
	return noResource
}
