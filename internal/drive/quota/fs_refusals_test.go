//go:build testhooks

package quota_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func repeatsTold(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if m := repeatsField.FindStringSubmatch(l); m != nil {
			out[i] = m[1]
		}
	}
	return out
}

var repeatsField = regexp.MustCompile(`repeats=(\d+)`)

const loopers = 8

func refusalLines(env *testenv.Env, id string) []string {
	var out []string
	for _, l := range env.Logs("Drive does not let the user change the file") {
		if strings.Contains(l, id) {
			out = append(out, l)
		}
	}
	return out
}

func TestRefusalsInALoopTakeALineInTenMinutes(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	locked := fstest.Foreign(env, "locked.txt", func(f *driveemulator.File) { f.CannotModify = true })
	other := fstest.Foreign(env, "other.txt", func(f *driveemulator.File) { f.CannotModify = true })
	env.Start()
	inos := map[string]uint64{}
	for _, name := range []string{"locked.txt", "other.txt"} {
		inos[name] = env.MustResolve(name).Ino
	}
	open := func(name string) {
		_, err := env.FS.Files.Open(context.Background(), inos[name], uint32(syscall.O_WRONLY))
		if !errors.Is(err, syscall.EACCES) {
			t.Errorf("an open of %s to write: %v, want EACCES", name, err)
		}
	}

	gate := make(chan struct{})
	var loops sync.WaitGroup
	for range loopers {
		loops.Go(func() {
			<-gate
			for range 96 / loopers {
				open("locked.txt")
			}
		})
	}
	close(gate)
	loops.Wait()
	open("other.txt")
	if got := refusalLines(env, other); len(got) != 1 {
		t.Fatalf("a refusal of another file takes %d lines, want 1", len(got))
	}
	for range 2 {
		env.Clock.Advance(10 * time.Minute)
		open("locked.txt")
	}
	if got := repeatsTold(refusalLines(env, locked)); !slices.Equal(got, []string{"", "95", ""}) {
		t.Fatalf("the lines of the refusals of the file tell the repeats %q, want none, 95, none", got)
	}
}
