//go:build testhooks

package quota_test

import (
	"bytes"
	"context"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func requireRangesAskedOnce(t *testing.T, env *testenv.Env) {
	t.Helper()

	if len(fstest.MediaRanges(env)) == 0 {
		t.Fatal("the read asked Drive nothing")
	}
	seen := map[string]bool{}
	for _, r := range fstest.MediaRanges(env) {
		if seen[r] {
			t.Fatalf("the range %s was asked twice: %v", r, fstest.MediaRanges(env))
		}
		seen[r] = true
	}
}

func TestDownloadQuotaOfAFileFailsAtOnceAndShows(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		content := testenv.RandomBytes(64*fstest.Kib, 61)
		id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", content)
		env.Emu.WriteFile(env.Emu.Root(), "other.bin", []byte("other"))
		env.Start()
		fh := fstest.OpenFile(t, env, "f.bin")
		fstest.MustRead(t, env, fh, 0, 8*fstest.Kib)
		testenv.WaitUntil(t, func() bool { return fstest.CachedBytes(fstest.Pieces(t, env, "f.bin")) == 8*fstest.Kib })
		if st := fstest.ReadStatus(t, env); !st.DownloadRefused.IsZero() {
			t.Fatalf("a refusal shows before any: %+v", st)
		}

		env.Emu.SetFileDownloadQuotaExceeded(id, true)
		env.Emu.ResetRequests()
		_, err := env.FS.Files.Read(context.Background(), fh, 32*fstest.Kib, make([]byte, 4*fstest.Kib))
		testenv.RequireErrno(t, err, syscall.EIO)
		requireRangesAskedOnce(t, env)
		if got := fstest.MustRead(t, env, fh, 0, 8*fstest.Kib); !bytes.Equal(got, content[:8*fstest.Kib]) {
			t.Fatal("the downloaded pieces read different after the refusal")
		}
		if got := fstest.ReadAll(t, env, "other.bin"); string(got) != "other" {
			t.Fatalf("another file reads %q", got)
		}
		st := fstest.ReadStatus(t, env)
		if !st.DownloadRefused.Equal(env.Clock.Now()) || st.RefusedPath != "My Drive/f.bin" {
			t.Fatalf("status shows the refusal as %v on %q", st.DownloadRefused, st.RefusedPath)
		}
		if len(env.Logs("download quota")) == 0 {
			t.Fatal("the log does not tell of the refusal")
		}

		env.Restart()
		if st := fstest.ReadStatus(t, env); st.RefusedPath != "My Drive/f.bin" {
			t.Fatalf("after a restart status shows the refusal on %q", st.RefusedPath)
		}
		env.Emu.SetFileDownloadQuotaExceeded(id, false)
		fh = fstest.OpenFile(t, env, "f.bin")
		got := fstest.MustRead(t, env, fh, 32*fstest.Kib, 4*fstest.Kib)
		if !bytes.Equal(got, content[32*fstest.Kib:36*fstest.Kib]) {
			t.Fatal("the file reads different once Drive lets it download")
		}

		testenv.WaitUntil(t, func() bool { return fstest.ReadStatus(t, env).DownloadRefused.IsZero() })
	})
}

func TestDownloadQuotaOfTheAccountLeavesCachedFilesReadable(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	cached := testenv.RandomBytes(4*fstest.Kib, 62)
	env.Emu.WriteFile(env.Emu.Root(), "cached.bin", cached)
	env.Emu.WriteFile(env.Emu.Root(), "cold.bin", []byte("cold"))
	env.Start()
	fstest.ReadAll(t, env, "cached.bin")
	env.Emu.Limits.SetDownloadQuotaExceeded(true)
	fh := fstest.OpenFile(t, env, "cold.bin")
	_, err := env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 4))
	testenv.RequireErrno(t, err, syscall.EIO)
	if got := fstest.ReadAll(t, env, "cached.bin"); !bytes.Equal(got, cached) {
		t.Fatal("a cached file reads different under the account's download quota")
	}
	if st := fstest.ReadStatus(t, env); st.RefusedPath != "My Drive/cold.bin" {
		t.Fatalf("status shows the refusal on %q", st.RefusedPath)
	}
}

func TestUsageCountsOutliveARestartAndLeaveAfterADay(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.WriteFile(env.Emu.Root(), "a.bin", testenv.RandomBytes(8*fstest.Kib, 63))
	env.Emu.WriteFile(env.Emu.Root(), "b.bin", testenv.RandomBytes(4*fstest.Kib, 64))
	env.Start()
	env.FS.SaveUsage()
	before := fstest.ReadStatus(t, env)
	if before.DayUnits == 0 {
		t.Fatal("the first load of My Drive spent no units")
	}

	fstest.ReadAll(t, env, "a.bin")
	env.FS.SaveUsage()
	after := fstest.ReadStatus(t, env)
	if after.DayBytes-before.DayBytes != 8*fstest.Kib || after.DayUnits-before.DayUnits != 200 {
		t.Fatalf("a download of 8 KiB counted %d bytes and %d units", after.DayBytes-before.DayBytes,
			after.DayUnits-before.DayUnits)
	}

	fstest.ReadAll(t, env, "b.bin")
	env.Restart()
	if st := fstest.ReadStatus(t, env); st.DayBytes != after.DayBytes+4*fstest.Kib || st.DayUnits != after.DayUnits+200 {
		t.Fatalf("after a restart the counts are %d bytes and %d units, want %d and %d",
			st.DayBytes, st.DayUnits, after.DayBytes+4*fstest.Kib, after.DayUnits+200)
	}
	env.Clock.Advance(25 * time.Hour)
	env.FS.SaveUsage()
	if st := fstest.ReadStatus(t, env); st.DayBytes != 0 || st.DayUnits != 0 {
		t.Fatalf("a day later the counts are %d bytes and %d units", st.DayBytes, st.DayUnits)
	}
}

func usageWarnings(env *testenv.Env, kind string) int {
	return countOf(env, kind, "downloaded bytes")
}

func countOf(env *testenv.Env, kind, what string) int {
	n := 0
	for _, line := range env.Logs(kind + " the project's free threshold") {
		if strings.Contains(line, what) {
			n++
		}
	}
	return n
}

func requireWarnings(t *testing.T, env *testenv.Env, wantNears, wantPassed int, when string) {
	t.Helper()
	nears, passed := usageWarnings(env, "nears"), usageWarnings(env, "passed")
	if nears != wantNears || passed != wantPassed {
		t.Fatalf("%s the log warns %d times that the count nears and %d that it passed, want %d and %d",
			when, nears, passed, wantNears, wantPassed)
	}
}

func TestUsageWarnsNearAndPastTheFreeThresholdOnceThroughTheMount(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)

	env.Tune = func(o *filesystem.Options) { o.Limits.FreeBytes, o.Limits.FreeUnits = 100*fstest.Kib, 1 }
	files := map[string][]byte{}
	for i, name := range []string{"a.bin", "b.bin", "c.bin", "d.bin", "e.bin", "f.bin", "g.bin"} {
		files[name] = testenv.RandomBytes(30*fstest.Kib, uint64(65+i))
		env.Emu.WriteFile(env.Emu.Root(), name, files[name])
	}
	env.Start()
	for _, name := range []string{"a.bin", "b.bin"} {
		fstest.ReadAll(t, env, name)
		env.FS.SaveUsage()
	}
	requireWarnings(t, env, 0, 0, "at 60% of the threshold")
	if countOf(env, "passed", "quota units") == 0 {
		t.Fatal("a count of units past a threshold of one unit does not warn")
	}
	fstest.ReadAll(t, env, "c.bin")
	env.FS.SaveUsage()
	env.FS.SaveUsage()
	requireWarnings(t, env, 1, 0, "at 90%")

	if got := fstest.ReadAll(t, env, "d.bin"); !bytes.Equal(got, files["d.bin"]) {
		t.Fatal("a file read past the threshold differs")
	}
	env.FS.SaveUsage()
	env.FS.SaveUsage()
	requireWarnings(t, env, 1, 1, "at 120%")

	env.Restart()
	env.FS.SaveUsage()
	if passed := usageWarnings(env, "passed"); passed != 2 {
		t.Fatalf("after a restart past the threshold the log warns %d times that it passed", passed)
	}

	env.Clock.Advance(25 * time.Hour)
	env.FS.SaveUsage()
	for _, name := range []string{"e.bin", "f.bin", "g.bin"} {
		fstest.ReadAll(t, env, name)
	}
	env.FS.SaveUsage()
	requireWarnings(t, env, 2, 2, "a new climb to 90%")
}
