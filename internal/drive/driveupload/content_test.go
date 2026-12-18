package driveupload_test

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
)

type failingReader struct {
	n   int
	err error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if r.n == 0 {
		return 0, r.err
	}
	k := min(len(p), r.n)
	clear(p[:k])
	r.n -= k
	return k, nil
}

func TestContentThatFailsLeavesDriveAsItWas(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	srv := httptest.NewServer(emu)
	defer srv.Close()
	ctx := context.Background()
	drive, err := driveapi.New(ctx, driveapi.Options{BaseURL: srv.URL, Limits: testenv.Limits(),
		HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	old := emu.WriteFile(emu.Root(), "old.bin", []byte("as it was"))
	ids, err := drive.GenerateIDs(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	broken := errors.New("the content broke")
	tries := 0
	content := func() io.Reader {
		tries++
		return &failingReader{n: 300 << 10, err: broken}
	}
	_, err = driveupload.New(drive).CreateFile(ctx, ids[0], "new.bin", emu.Root(), "application/octet-stream",
		time.Now(), 1<<20, content)
	if !errors.Is(err, broken) {
		t.Fatalf("the create got %v, want the error of its content", err)
	}
	_, err = driveupload.New(drive).UpdateContent(ctx, old, "application/octet-stream", time.Now(), 1<<20, content)
	if !errors.Is(err, broken) {
		t.Fatalf("the update got %v, want the error of its content", err)
	}
	if tries != 2 {
		t.Fatalf("the content was opened %d times, want once for each request", tries)
	}
	if _, ok := emu.Get(ids[0]); ok {
		t.Fatal("Drive holds a file whose content broke")
	}
	if f, _ := emu.Get(old); string(f.Content) != "as it was" {
		t.Fatalf("Drive holds %q in place of the old content", f.Content)
	}
}
