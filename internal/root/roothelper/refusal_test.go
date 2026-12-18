package roothelper

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestARefusalIsToldByItsCodeNotItsWords(t *testing.T) {
	t.Parallel()
	for code, is := range map[string]error{CodeNotApproved: folderlist.ErrNotApproved,
		CodePlaceTaken: folderlist.ErrPlaceTaken} {
		if got := codeOf(fmt.Errorf("/place: %w: more", is)); got != code {
			t.Errorf("the code of %v is %q, want %q", is, got, code)
		}
		err := Refusal("other words", code)
		if !errors.Is(err, is) || err.Error() != "other words" {
			t.Errorf("the refusal of the code %s is %v, and is not told as %v", code, err, is)
		}
		if got := codeOf(errors.New(is.Error())); got != "" {
			t.Errorf("the words of %v alone have the code %q", is, got)
		}
		if err := Refusal(is.Error(), ""); errors.Is(err, is) {
			t.Errorf("an answer without a code is told as %v by its words", is)
		}
	}
}

func TestTheCodeOfARefusalReachesTheDaemon(t *testing.T) {
	t.Parallel()
	th := newTestHelper(t)
	th.places = nil
	daemon, conn := net.Pipe()
	served := make(chan error, 1)
	go func() { served <- th.serve(conn) }()
	h := connected(daemon)
	err := h.Bind(filepath.Join(th.mountPoint, "Work"), filepath.Join(th.outside, "place"))
	if !errors.Is(err, folderlist.ErrNotApproved) {
		t.Errorf("a bind at a place root did not approve gave the daemon %v", err)
	}
	daemon.Close()
	if err := <-served; err != nil {
		t.Fatalf("the helper ended with %v", err)
	}
}
