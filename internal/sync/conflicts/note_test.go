package conflicts

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func hasField(text, name string) bool {
	return regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `: \S`).MatchString(text)
}

func (s settling) noteOf(t *testing.T, lost, note stored.Item) string {
	t.Helper()
	if note.Parent != lost.Parent || note.Name != lost.Name+" (note).txt" {
		t.Fatalf("the note %q lies apart from %q", note.Name, lost.Name)
	}
	text := string(s.cached(t, note.ID, note.Size))
	if !strings.Contains(text, "File: "+lost.Name+"\n") || !hasField(text, "Was in Drive") ||
		!hasField(text, "Reason") {
		t.Fatalf("the note beside %q says %q", lost.Name, text)
	}
	return text
}
