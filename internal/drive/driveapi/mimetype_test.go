package driveapi

import (
	"strings"
	"testing"
)

func TestTheTypeOfAFileIsBareAndTheSameOnEveryMachine(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"page.html":  "text/html",
		"Note.TXT":   "text/plain",
		"data.xml":   "text/xml",
		"report.pdf": "application/pdf",
		"a.docx":     "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"blob.qqq":   "application/octet-stream",
		"noext":      "application/octet-stream",
	} {
		if got := MimeFor(name); got != want {
			t.Errorf("MimeFor(%q) = %q, want %q", name, got, want)
		}
	}
	for ext := range mimeTypes {
		if strings.Contains(mimeTypes[ext], ";") {
			t.Errorf("the type of %s holds a parameter: %q", ext, mimeTypes[ext])
		}
	}
}
