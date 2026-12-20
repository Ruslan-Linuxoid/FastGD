package encryption

import (
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (p *Policy) refusedMove(src stored.Item, to string) (refusal syscall.Errno, inside string) {
	marks := p.Marked()
	if len(marks) == 0 || src.SealedFolder || nearest(p.store, src.Parent, marks) == nearest(p.store, to, marks) {
		return 0, ""
	}
	if src.Kind != drivekinds.KindDir {
		return syscall.EXDEV, ""
	}
	for _, m := range marks {
		if dir, err := p.store.ByID(m); err == nil && nearest(p.store, dir.Parent, []string{src.ID}) != "" {
			return syscall.EACCES, m
		}
	}
	return syscall.EXDEV, ""
}

func (p *Policy) Sends(it stored.Item) (seal, unseal bool, err error) {
	mark, err := p.sealedBy(it)
	if err != nil {
		return false, false, err
	}
	seal = mark != ""
	return seal, !seal && it.SealSize > 0, nil
}

type Resealing int

const (
	ResealKeep Resealing = iota
	ResealWaits
	ResealSend
)

func (p *Policy) Resealing(it stored.Item) Resealing {
	switch {
	case it.Kind != drivekinds.KindFile || !it.RExists:
		return ResealKeep
	case it.ContentLocal():
		return ResealWaits
	case (p.SealedBy(it) != "") == (it.SealSize > 0):
		return ResealKeep
	case it.SealSize > 0 && nearest(p.store, it.Parent, p.Switching()) == "":

		return ResealKeep
	case !it.Denied.Has(drivekinds.DenyModify):
		return ResealSend
	}
	if _, told := p.cannot.LoadOrStore(it.ID, true); !told {
		path, err := p.store.Path(it.ID)
		if err != nil {
			path = it.ID
		}
		p.log.Error("a file of a folder marked to seal stays as it is in Drive: the user may not edit it",
			"path", path, "sealed", it.SealSize > 0)
	}
	return ResealKeep
}
