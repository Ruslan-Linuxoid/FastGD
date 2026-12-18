package driveapi_test

import (
	"context"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestASealGoesWithTheContentWritten(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator",
		HTTPClient: &http.Client{Transport: inprocess.Transport(emu)}})
	if err != nil {
		t.Fatal(err)
	}
	requireSealGoesWith(t, cl, emu)
}

func requireSealGoesWith(t *testing.T, cl *driveapi.Client, emu *driveemulator.Emulator) {
	t.Helper()
	ctx := context.Background()
	ids, err := cl.GenerateIDs(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	body := func(s string) func() io.Reader { return func() io.Reader { return strings.NewReader(s) } }
	seal := driveapi.Seal{Size: 5}
	f, err := driveupload.New(cl).CreateFile(ctx, ids[0], "a.txt", emu.Root(), "text/plain", time.Now(), 6, body("sealed"),
		driveupload.Sealed(seal))
	if err != nil || f.Seal == nil || *f.Seal != seal {
		t.Fatalf("the created file carries the seal %+v, %v; want %+v", f, err, seal)
	}
	if got, err := cl.Get(ctx, ids[0]); err != nil || got.Seal == nil || *got.Seal != seal {
		t.Fatalf("the file read back carries the seal %+v, %v", got, err)
	}
	if f, err = driveupload.New(cl).UpdateContent(ctx, ids[0], "text/plain", time.Now(), 4, body("open"),
		driveupload.Unsealed()); err != nil ||
		f.Seal != nil {
		t.Fatalf("the file written open carries the seal %+v, %v", f, err)
	}
}

func TestAFolderIsMarkedToSeal(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator",
		HTTPClient: &http.Client{Transport: inprocess.Transport(emu)}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dir := emu.Mkdir(emu.Root(), "Vault")
	file := emu.WriteFile(dir, "a.txt", []byte("a"))
	for _, id := range []string{dir, emu.Root()} {
		for _, on := range []bool{true, false} {
			f, err := cl.UpdateMeta(ctx, id, driveapi.MetaUpdate{SealFolder: &on})
			if err != nil || f.SealedFolder != on {
				t.Fatalf("the folder %s with its mark set to %v comes back as %+v, %v", id, on, f, err)
			}
			if got, err := cl.Get(ctx, id); err != nil || got.SealedFolder != on {
				t.Fatalf("the folder %s read back with its mark set to %v is %+v, %v", id, on, got, err)
			}
		}
	}
	if got, err := cl.Get(ctx, file); err != nil || got.SealedFolder {
		t.Fatalf("a file is told as a folder marked to seal: %+v, %v", got, err)
	}
}

func TestTheMarkOfAWalkGoesBesideTheMarkOfTheFolder(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	cl, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator",
		HTTPClient: &http.Client{Transport: inprocess.Transport(emu)}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dir := emu.Mkdir(emu.Root(), "Vault")
	on := true
	if _, err := cl.UpdateMeta(ctx, dir, driveapi.MetaUpdate{SealFolder: &on}); err != nil {
		t.Fatal(err)
	}
	for _, walk := range []string{"m1 1700000000", "m2 1700000300", ""} {
		if _, err := cl.UpdateMeta(ctx, dir, driveapi.MetaUpdate{SealWalk: &walk}); err != nil {
			t.Fatal(err)
		}
		got, err := cl.SealWalk(ctx, dir)
		if err != nil || got != walk {
			t.Fatalf("the mark of the walk set to %q reads %q, %v", walk, got, err)
		}
		if f, err := cl.Get(ctx, dir); err != nil || !f.SealedFolder {
			t.Fatalf("the folder lost its mark to seal with the mark of the walk %q: %+v, %v", walk, f, err)
		}
	}
}
