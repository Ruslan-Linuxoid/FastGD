package watch

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestAFolderOfAnotherUserIsToldOfOnce(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	f := refusedFolders{seen: map[string]bool{}, log: slog.New(slog.NewTextHandler(&out, nil)), every: 7 * time.Minute}
	why := errors.New("not a folder of the owner of the mount")
	for _, at := range []struct{ place, rel string }{
		{"/a", "of-root"}, {"/a", "of-root"}, {"/a", "other"}, {"/b", "of-root"}, {"/a", "of-root"},
	} {
		f.tell(Place{Name: at.place, UID: 1000}, at.rel, why)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	const tail = ": not a folder of the owner of the mount, uid 1000; once it is yours, it goes to Drive with the pass " +
		"every 7m0s"
	want := []string{
		"/a: the folder of-root is not watched" + tail,
		"/a: the folder other is not watched" + tail,
		"/b: the folder of-root is not watched" + tail,
	}
	if len(lines) != len(want) {
		t.Fatalf("the log tells:\n%s\nwant a line for each of:\n%s", out.String(), strings.Join(want, "\n"))
	}
	for i, line := range lines {
		if !strings.Contains(line, want[i]) {
			t.Fatalf("line %d of the log is %q, want %q in it", i, line, want[i])
		}
	}
}
