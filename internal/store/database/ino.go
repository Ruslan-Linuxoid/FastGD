package database

import (
	"strconv"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

var shown = func() string {
	ks := make([]string, len(drivekinds.Listed()))
	for i, k := range drivekinds.Listed() {
		ks[i] = strconv.Itoa(int(k))
	}
	return "trashed = 0 AND kind IN (" + strings.Join(ks, ", ") + ")"
}()
