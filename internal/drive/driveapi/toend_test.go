package driveapi_test

import (
	"io"
	"math"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestAReadUpToTheEndTakesWhatThereIs(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	cl := changesClient(t, emu, io.Discard)
	emu.Put(driveemulator.File{ID: "empty0000001", Name: "empty.bin", Parents: []string{emu.Root()}})
	emu.Put(driveemulator.File{ID: "full00000001", Name: "full.bin", Parents: []string{emu.Root()},
		Content: []byte("abcde")})
	var got []byte
	keep := func(b []byte) error {
		got = append(got, b...)
		return nil
	}
	rev := emu.Revisions("empty0000001")[0].ID
	if err := cl.StreamRevision(t.Context(), "empty0000001", rev, 0, math.MaxInt64, keep); err != nil || len(got) != 0 {
		t.Errorf("the empty revision reads %q, %v; want nothing", got, err)
	}
	if err := cl.Stream(t.Context(), "full00000001", 2, math.MaxInt64, keep); err != nil || string(got) != "cde" {
		t.Errorf("the file from 2 on reads %q, %v; want cde", got, err)
	}
}
