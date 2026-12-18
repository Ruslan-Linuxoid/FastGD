package filesystem

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func fixed(it stored.Item) bool {
	return drivekinds.IsVirtual(it.ID) || drivekinds.IsVirtual(it.Parent) && !it.Lost
}

func fixedIn(parent stored.Item) bool { return drivekinds.IsVirtual(parent.ID) }
