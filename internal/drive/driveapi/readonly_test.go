package driveapi_test

import (
	"context"
	"errors"
	"net/http"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func TestAReadOnlyClientAsksDriveNoChange(t *testing.T) {
	emu := driveemulator.New()
	id := emu.WriteFile(emu.Root(), "a.txt", []byte("a"))
	cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator", ReadOnly: true,
		HTTPClient: &http.Client{Transport: inprocess.Transport(emu)}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if f, err := cl.Get(ctx, id); err != nil || f.Name != "a.txt" {
		t.Fatalf("a read-only client reads %+v, %v", f, err)
	}
	emu.ResetRequests()
	for what, call := range map[string]func() error{
		"create a folder": func() error {
			_, err := cl.CreateFolder(ctx, "", "new", emu.Root(), time.Now())
			return err
		},
		"rename": func() error {
			_, err := cl.UpdateMeta(ctx, id, driveapi.MetaUpdate{Name: "b.txt"})
			return err
		},
		"generate fileIds": func() error {
			_, err := cl.GenerateIDs(ctx, 1)
			return err
		},
		"unkeep a revision": func() error { return cl.KeepRevision(ctx, id, "1", false) },
	} {
		if err := call(); !errors.Is(err, driveerrors.ErrReadOnly) || !errors.Is(err, syscall.EROFS) {
			t.Errorf("%s: %v, want the read-only EROFS", what, err)
		}
	}
	if r := emu.Requests(); len(r) != 0 {
		t.Errorf("a read-only client asked Drive %+v", r)
	}
}
