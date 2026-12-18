//go:build e2e

package e2e

import (
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestTheBindingOfAFolderDeletedIsIgnored(t *testing.T) {
	requireTheBindingOfAFolderGoneIgnored(t, func(e *emu, docs string) { e.Delete(docs) })
}

func TestTheBindingOfAFolderGoneFromMyDriveIsIgnored(t *testing.T) {
	requireTheBindingOfAFolderGoneIgnored(t, func(e *emu, docs string) {
		e.TellParentless(driveemulator.ParentlessRemoved)
		e.Update(docs, func(f *driveemulator.File) { f.Parents = nil })
	})
}

func requireTheBindingOfAFolderGoneIgnored(t *testing.T, gone func(e *emu, docs string)) {
	t.Helper()
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	at := places(t, d)
	d.mustMount("add", "My Drive/Work/Docs", at+"/docs")
	d.stop()
	d.start()
	requireA(t, at+"/docs/a.txt")
	gone(e, docs)

	waitFor(t, "the binding is ignored", func() bool {
		return strings.Contains(d.mustMount("list"), "ignored: deleted in Drive, or gone from My Drive")
	})
	if mounted(at + "/docs") {
		t.Fatal("the binding of an ignored row is still mounted")
	}
}
