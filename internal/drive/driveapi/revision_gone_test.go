package driveapi_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func TestARevisionOfAFileGoneIsTheFileGone(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	cl := changesClient(t, emu, io.Discard)
	ctx := context.Background()
	id := emu.WriteFile(emu.Root(), "f.bin", []byte("one"))
	rev := emu.Revisions(id)[0].ID
	if _, err := cl.RevisionKept(ctx, id, "missing"); !errors.Is(err, driveerrors.ErrNoRevision) ||
		errors.Is(err, driveerrors.ErrNotFound) {
		t.Fatalf("a revision gone from a file Drive holds gives %v, want ErrNoRevision", err)
	}
	if err := cl.DeleteRevision(ctx, id, "missing"); err != nil {
		t.Fatalf("the delete of a revision gone from the file fails: %v", err)
	}
	emu.Delete(id)
	sink := func([]byte) error { return nil }
	for what, err := range map[string]error{
		"the content": cl.StreamRevision(ctx, id, rev, 0, 3, sink),
		"the mark":    func() error { _, err := cl.RevisionKept(ctx, id, rev); return err }(),
		"the delete":  cl.DeleteRevision(ctx, id, rev),
	} {
		if !errors.Is(err, driveerrors.ErrNotFound) || errors.Is(err, driveerrors.ErrNoRevision) {
			t.Errorf("%s of a revision of a file gone gives %v, want ErrNotFound", what, err)
		}
	}
}
