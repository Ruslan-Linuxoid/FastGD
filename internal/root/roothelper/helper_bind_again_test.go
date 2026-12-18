package roothelper

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func gone(t *testing.T, path string, back bool) func(string) error {
	t.Helper()
	return func(step string) error {
		if step != StepBeforeMount {
			return nil
		}
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
		if back {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Error(err)
			}
		}
		return nil
	}
}

func TestAFolderTheKernelLostIsOpenedAgainAndBound(t *testing.T) {
	t.Parallel()
	th := newTestHelper(t)
	source := filepath.Join(th.mountPoint, "Work/Docs")
	place := filepath.Join(th.outside, "place")
	th.fault = gone(t, source, true)
	if err := th.bind(source, place); err != nil {
		t.Fatalf("bind: %v", err)
	}
	if len(th.mounted) != 1 || th.mounted[0] != [2]string{source, place} {
		t.Fatalf("mounted %q", th.mounted)
	}
}

func TestAFolderGoneForGoodIsNotBound(t *testing.T) {
	t.Parallel()
	th := newTestHelper(t)
	source := filepath.Join(th.mountPoint, "Work/Docs")
	th.fault = gone(t, source, false)
	err := th.bind(source, filepath.Join(th.outside, "place"))
	if !errors.Is(err, unix.ENOENT) {
		t.Fatalf("bind of a folder that is gone: %v", err)
	}
	if len(th.mounted) != 0 {
		t.Fatalf("mounted %q", th.mounted)
	}
}
