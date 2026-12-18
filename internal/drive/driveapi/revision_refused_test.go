package driveapi_test

import (
	"context"
	"io"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func TestDriveRefusesTheRevisionOfAFileNotToBeDownloaded(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	cl := changesClient(t, emu, io.Discard)
	emu.Put(driveemulator.File{ID: "fixed0000001", Name: "fixed.bin", Parents: []string{emu.Root()},
		Content: []byte("fixed"), Rights: driveemulator.Rights{CannotDownload: true}})
	rev := emu.Revisions("fixed0000001")[0].ID
	err := cl.StreamRevision(context.Background(), "fixed0000001", rev, 0, 5, func([]byte) error { return nil })
	if err == nil || !driveerrors.IsRefusal(err) {
		t.Fatalf("the revision of a file not to be downloaded gives %v", err)
	}
}
