//go:build testhooks

package foldercopy_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type answeredLate struct {
	next http.RoundTripper
	once *sync.Once
	then func()
}

func (a answeredLate) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := a.next.RoundTrip(r)
	if err == nil && r.Method == http.MethodPatch && strings.Contains(r.URL.RawQuery, "addParents") {
		a.once.Do(a.then)
	}
	return resp, err
}

func TestAFolderMovedBackWhileItsMoveIsSentGoesBack(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.Mkdir(env.Emu.Mkdir(env.Emu.Root(), "Holder"), "Inner")
	env.Emu.Mkdir(env.Emu.Root(), "Plain")

	back := func() { fstest.Rename(t, env, "Plain", "Inner", "Holder", "Inner") }
	cl, err := driveapi.New(context.Background(), driveapi.Options{
		BaseURL: env.Srv.URL, Limits: testenv.Limits(),
		HTTPClient: &http.Client{Transport: answeredLate{env.Transport(), new(sync.Once), back}},
	})
	if err != nil {
		t.Fatal(err)
	}
	env.Drive = cl
	env.Start()
	fstest.Rename(t, env, "Holder", "Inner", "Plain", "Inner")
	fstest.UploadAll(t, env)
	fstest.Poll(t, env)
	fstest.UploadAll(t, env)
	if _, ok := env.Emu.ByPath("Holder", "Inner"); !ok {
		t.Error("the folder moved back is not back in Drive")
	}
	if _, err := env.Resolve("Holder/Inner"); err != nil {
		t.Errorf("the folder moved back is not back here: %v", err)
	}
}

func TestAFolderMovedBackBeforeItsMoveIsSentSendsNothing(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	inner := env.Emu.Mkdir(env.Emu.Mkdir(env.Emu.Root(), "Holder"), "Inner")
	env.Emu.Mkdir(env.Emu.Root(), "Plain")
	env.Start()
	env.Emu.ResetRequests()
	fstest.Rename(t, env, "Holder", "Inner", "Plain", "Inner")
	fstest.Rename(t, env, "Plain", "Inner", "Holder", "Inner")
	if ops, err := env.FS.Rows().Ops(stored.Ino(env.MustResolve("Holder/Inner").Ino)); err != nil || len(ops) != 0 {
		t.Fatalf("the folder moved back keeps the operations %v, %v", ops, err)
	}
	fstest.UploadAll(t, env)
	for _, r := range env.Emu.Requests() {
		if r.Method == http.MethodPatch && strings.Contains(r.Path, inner) {
			t.Fatalf("a move put back went to Drive: %s %s", r.Method, r.Path)
		}
	}
	if _, ok := env.Emu.ByPath("Holder", "Inner"); !ok {
		t.Error("the folder is not in Holder in Drive")
	}
}
