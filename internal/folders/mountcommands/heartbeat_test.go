package mountcommands

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestASilentDaemonFailsASealAndASync(t *testing.T) {
	t.Parallel()
	c, place := silent(t, 100*time.Millisecond)
	if _, err := c.send(Ask{Op: OpSeal, Target: place}); !errors.Is(err, ErrNoAnswer) {
		t.Fatalf("a seal at a silent daemon got %v, want ErrNoAnswer", err)
	}
	if _, err := c.Sync(); !errors.Is(err, ErrNoAnswer) {
		t.Fatalf("a sync at a silent daemon got %v, want ErrNoAnswer", err)
	}
}

func TestALongChangeAtALiveDaemonEnds(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{heard: make(chan struct{}, 1)}
	c, place := served(t, b)
	c.Wait = 100 * time.Millisecond
	for _, req := range []Ask{{Op: OpAdd, Path: "Docs", Target: place, Mode: "backup"},
		{Op: OpMode, Target: place, Mode: "mirror"}, {Op: OpSeal, Target: place}, {Op: OpRemove, Target: place}} {
		if err := c.Change(req, &bytes.Buffer{}); err != nil {
			t.Fatalf("a long mount %s at a live daemon failed: %v", req.Op, err)
		}
	}
}
