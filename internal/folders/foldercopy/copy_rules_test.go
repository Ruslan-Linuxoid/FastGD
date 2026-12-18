package foldercopy

import (
	"testing"
)

func TestServiceFilesStayOutOfABackup(t *testing.T) {
	t.Parallel()
	for rel, want := range map[string]bool{"a.txt": false, "x/.~lock.a.odt#": true, "a.swp/b.txt": true,
		"~$report.docx": true, "Thumbs.db": true, "docs/report.docx": false, "x/.fastgd-ABCDEFGH2345": true,
		"x/.fastgd-gone-12-345": true, ".fastgd-notes.txt": false} {
		if got := unsentPath(rel); got != want {
			t.Errorf("%s stays out: %v, want %v", rel, got, want)
		}
	}
}
