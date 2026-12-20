//go:build e2e

package e2e

import (
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestARenameInDriveKeepsTheBinding(t *testing.T) {
	for _, c := range []struct{ name, renamed, path string }{
		{"the folder", "Docs", "/Work/Papers"},
		{"a folder above", "Work", "/Desk/Docs"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := startEmu(t)
			work := e.Mkdir(e.Root(), "Work")
			docs := e.Mkdir(work, "Docs")
			e.WriteFile(docs, "a.txt", []byte("a"))
			ids := map[string]string{"Docs": docs, "Work": work}
			names := map[string]string{"Docs": "Papers", "Work": "Desk"}
			d := newDaemon(t, e)
			d.start()
			place := places(t, d) + "/docs"
			if out := d.mustMount("add", "My Drive/Work/Docs", place); strings.TrimSpace(out) != "bound" {
				t.Fatalf("mount add said %q", out)
			}
			first := mountsAt(t, place)
			e.Update(ids[c.renamed], func(f *driveemulator.File) { f.Name = names[c.renamed] })
			waitFor(t, "the list follows the folder", func() bool {
				return strings.Contains(d.mustMount("list"), c.path)
			})

			waitPolls(t, e, 3)
			for _, again := range []string{"bound a folder of the mount", "unbind a binding", "bind a folder of the list"} {
				if strings.Contains(d.out.String(), again) {
					t.Fatalf("the watch went to bind the folder again: the log tells %q\n%s", again, d.out)
				}
			}
			if now := mountsAt(t, place); len(first) != 1 || strings.Join(now, " ") != strings.Join(first, " ") {
				t.Fatalf("the mounts at %s are %v, then %v; want one, the same", place, first, now)
			}
			requireA(t, place+"/a.txt")
			d.stop()
		})
	}
}
