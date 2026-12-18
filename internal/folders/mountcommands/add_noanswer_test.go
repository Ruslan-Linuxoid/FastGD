package mountcommands

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func TestAnAddWithNoAnswerKeepsItsApproval(t *testing.T) {
	t.Parallel()
	c, place := silent(t, 50*time.Millisecond)
	err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place}, &bytes.Buffer{})
	if !errors.Is(err, ErrNoAnswer) {
		t.Fatalf("an add to a silent daemon gave %v", err)
	}
	want := []rootfiles.Place{{Target: place, Mode: folderlist.Stream}}
	if got := approved(c); !slices.Equal(got, want) {
		t.Errorf("after an add with no answer the places are %v, want %v", got, want)
	}
}

func TestAnUnknownChangeIsRefused(t *testing.T) {
	t.Parallel()
	c, place := silent(t, 50*time.Millisecond)
	if err := c.Change(Ask{Op: "move", Target: place}, &bytes.Buffer{}); err == nil || errors.Is(err, ErrNoAnswer) {
		t.Fatalf("an unknown change gave %v", err)
	}
	if got := approved(c); len(got) != 0 {
		t.Errorf("an unknown change approved %v", got)
	}
}
