package driveapi

import (
	"errors"
	"testing"

	"google.golang.org/api/drive/v3"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func TestTheRemovalOfABadIDIsRefused(t *testing.T) {
	t.Parallel()
	_, err := changeOf(&drive.Change{ChangeType: "file", FileId: "../etc", Removed: true})
	if !errors.Is(err, driveerrors.ErrBadID) {
		t.Errorf("a removal of the fileId ../etc gives %v, want ErrBadID", err)
	}
}
