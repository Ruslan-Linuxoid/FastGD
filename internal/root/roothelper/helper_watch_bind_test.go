package roothelper

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAPlaceBeingBoundIsLeftAsItIs(t *testing.T) {
	t.Parallel()
	th := newTestHelper(t)
	place := filepath.Join(th.outside, "place")
	if err := os.Mkdir(place, 0o755); err != nil {
		t.Fatal(err)
	}
	var st unix.Stat_t
	if err := unix.Stat(place, &st); err != nil {
		t.Fatal(err)
	}
	same := false
	th.fault = on(StepBeforeMount, func(string) {

		if err := os.Rename(place, place+".under"); err != nil {
			t.Error(err)
		}
		if err := os.Mkdir(place, 0o755); err != nil {
			t.Error(err)
		}
		same = placePaths{h: th.helper}.Same(place, st.Dev, st.Ino)
	})
	if err := th.bind(filepath.Join(th.mountPoint, "Work/Docs"), place); err != nil {
		t.Fatal(err)
	}
	if !same {
		t.Fatal("a place being bound is taken for a disk mounted over it")
	}
}

func TestTheMarkOfABindEndsWithIt(t *testing.T) {
	t.Parallel()
	th := newTestHelper(t)
	source := filepath.Join(th.mountPoint, "Work/Docs")
	bound := filepath.Join(th.outside, "bound")
	if err := th.bind(source, bound); err != nil {
		t.Fatal(err)
	}
	if th.binding.Has(bound) {
		t.Fatal("a place bound is still marked as being bound")
	}
	failed := filepath.Join(th.outside, "failed")
	th.fault = func(step string) error {
		if step == StepBeforeMount {
			return errors.New("the bind fails before its mount")
		}
		return nil
	}
	if err := th.bind(source, failed); err == nil {
		t.Fatal("the bind went through its fault")
	}
	if th.binding.Has(failed) {
		t.Fatal("a place whose bind failed is still marked as being bound")
	}
}

func TestTheWatchSeesTheBindsOfTheHelperOfBinds(t *testing.T) {
	t.Parallel()
	hs := helpersOf(slog.New(slog.DiscardHandler), t.TempDir(), 1, 1, "", [2]uint32{0o644, 0o755})
	defer hs[0].binding.Add("/place")()
	if !hs[2].binding.Has("/place") {
		t.Fatal("the helper of watches does not see a bind under way on the connection of binds")
	}
}
