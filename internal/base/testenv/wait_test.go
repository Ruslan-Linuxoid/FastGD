package testenv

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitUntilInABubbleCountsTheBubblesTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := WallNow()
		WaitUntil(t, func() bool {

			ts := syscall.NsecToTimespec(int64(100 * time.Millisecond))
			_ = syscall.Nanosleep(&ts, nil)
			return WallNow().Sub(start) > 6*time.Second
		})
	})
}

const wallWaitEnv = "FASTGD_WALL_WAIT"

func TestAWaitOutsideABubbleFailsUnlessNamed(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run", "^TestAWaitOnTheWallClock$")
	cmd.Env = append(os.Environ(), wallWaitEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "TestAWaitOnTheWallClock waits on the wall clock") {
		t.Fatalf("a wait on the wall clock of a test not named ended with %v:\n%s", err, out)
	}
}

func TestAWaitOnTheWallClock(t *testing.T) {
	if os.Getenv(wallWaitEnv) == "" {
		t.Skip("run by TestAWaitOutsideABubbleFailsUnlessNamed")
	}
	WaitUntil(t, func() bool { return true })
}

func TestOnlyANamedTestWaitsOnTheWallClock(t *testing.T) {
	t.Parallel()
	const named = "TestAFileLockedForLongHoldsNoOtherFile"
	for _, c := range []struct{ dir, name string }{
		{"internal/mount/filesystem", "TestNotNamed/sub"}, {"internal/folders/linkedfolders", named},
	} {
		top, _, _ := strings.Cut(c.name, "/")
		if got := wallWaitRefused(c.dir, c.name); !strings.HasPrefix(got, top+" waits on the wall clock") {
			t.Errorf("%s of %s waits on the wall clock, refused with %q", c.name, c.dir, got)
		}
	}
	if got := wallWaitRefused("internal/content/localedits", named+"/sub"); got != "" {
		t.Fatalf("a subtest of a named test may not wait on the wall clock: %q", got)
	}
}

func TestTheFolderOfATestIsThatOfItsPackage(t *testing.T) {
	t.Parallel()
	if got := testDir(t.Name()); got != "internal/base/testenv" {
		t.Fatalf("the folder of %s is %q, want internal/base/testenv", t.Name(), got)
	}
	t.Run("sub", func(t *testing.T) {
		t.Parallel()
		if got := testDir(t.Name()); got != "internal/base/testenv" {
			t.Fatalf("the folder of %s is %q, want internal/base/testenv", t.Name(), got)
		}
	})
}
