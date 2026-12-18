package modeswitch

import (
	"cmp"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

var modes = map[string]folderlist.Mode{"stream": folderlist.Stream, "download": folderlist.Download,
	"backup": folderlist.Backup, "mirror": folderlist.Mirror}

func ModeOf(name string) (folderlist.Mode, error) {
	mode, ok := modes[name]
	if !ok {
		return "", fmt.Errorf("unknown mode %q", name)
	}
	return mode, nil
}

func ModeOfNew(name string) (folderlist.Mode, error) { return ModeOf(cmp.Or(name, "stream")) }
