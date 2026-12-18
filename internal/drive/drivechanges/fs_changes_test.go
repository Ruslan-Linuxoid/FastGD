//go:build testhooks

package drivechanges_test

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestChangesInDriveReachTheMount(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	root := emu.Root()
	docs := emu.Mkdir(root, "Docs")
	other := emu.Mkdir(root, "Other")
	edited := emu.WriteFile(docs, "edited.txt", []byte("old content"))
	renamed := emu.WriteFile(docs, "old-name.txt", []byte("r"))
	moved := emu.WriteFile(docs, "moved.txt", []byte("m"))
	trashed := emu.WriteFile(docs, "trashed.txt", []byte("t"))
	restored := emu.Put(driveemulator.File{Name: "restored.txt", MimeType: "text/plain", Parents: []string{docs},
		Trashed: true,
		Content: []byte("back")})
	deleted := emu.WriteFile(docs, "deleted.txt", []byte("d"))
	env.Start()
	if got := fstest.ReadAll(t, env, "Docs/edited.txt"); string(got) != "old content" {
		t.Fatalf("edited.txt before the change: %q", got)
	}

	emu.WriteFile(docs, "new.txt", []byte("n"))
	emu.Update(edited, func(f *driveemulator.File) { f.Content = []byte("new, longer content") })
	emu.Update(renamed, func(f *driveemulator.File) { f.Name = "new-name.txt" })
	emu.Update(moved, func(f *driveemulator.File) { f.Parents = []string{other} })
	emu.Update(trashed, func(f *driveemulator.File) { f.Trashed = true })
	emu.Update(restored, func(f *driveemulator.File) { f.Trashed = false })
	emu.Delete(deleted)
	fstest.Poll(t, env)

	want := []string{"edited.txt", "new-name.txt", "new.txt", "restored.txt"}
	if got := env.Names("Docs"); !slices.Equal(got, want) {
		t.Fatalf("Docs lists %q, want %q", got, want)
	}
	if got := env.Names("Other"); !slices.Equal(got, []string{"moved.txt"}) {
		t.Fatalf("Other lists %q", got)
	}
	if got := fstest.ReadAll(t, env, "Docs/edited.txt"); string(got) != "new, longer content" {
		t.Fatalf("edited.txt after the change reads %q", got)
	}
}

func TestChangesTokenSurvivesRestart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	f := emu.WriteFile(emu.Root(), "f.txt", []byte("1"))
	env.Start()

	emu.Update(f, func(f *driveemulator.File) { f.Name = "while-down.txt" })
	env.Restart()
	emu.ResetRequests()
	fstest.Poll(t, env)
	if got := env.Names(""); !slices.Equal(got, []string{"while-down.txt"}) {
		t.Fatalf("root lists %q after catching up", got)
	}
	for _, r := range emu.Requests() {
		if r.Path == "/drive/v3/files" {
			t.Fatalf("catching up listed Drive again: %+v", r)
		}
	}
}

func TestPollThatFailsBeforeTheDatabaseIsRepeated(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		var failing atomic.Bool
		fault := errors.New("the poll is cut short")
		env.Tune = func(o *filesystem.Options) {
			o.Fault = func(step string) error {
				if step != drivechanges.FaultPoll {
					return nil
				}
				if failing.Load() {
					return fault
				}
				return nil
			}
		}
		id := env.Emu.WriteFile(env.Emu.Root(), "f.txt", []byte("the first version"))
		env.Start()
		fstest.ReadClosed(t, env, "f.txt")
		token, _, err := env.FS.Store().GetState(statekeys.ChangesToken)
		if err != nil {
			t.Fatal(err)
		}
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("the second version, longer") })
		failing.Store(true)
		if err := env.FS.PollChanges(context.Background()); !errors.Is(err, fault) {
			t.Fatalf("the poll got %v, want the fault", err)
		}
		if now, _, _ := env.FS.Store().GetState(statekeys.ChangesToken); now != token {
			t.Fatalf("the poll that failed moved the token from %q to %q", token, now)
		}
		if it := fstest.Item(t, env, "f.txt"); it.Size != int64(len("the first version")) {
			t.Fatalf("the poll that failed left the file with %d bytes in the database", it.Size)
		}
		failing.Store(false)
		fstest.Poll(t, env)
		if got := fstest.ReadAll(t, env, "f.txt"); string(got) != "the second version, longer" {
			t.Fatalf("after the poll went again the file reads %q", got)
		}
		fstest.RequireNoLost(t, env)
	})
}
