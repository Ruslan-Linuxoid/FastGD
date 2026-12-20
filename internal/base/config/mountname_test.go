package config

import "testing"

func TestTheMountFolderIsNamedByWhatComesBeforeTheAt(t *testing.T) {
	for email, want := range map[string]string{
		"a@gmail.com":      "/in/a",
		"a@GMail.com":      "/in/a",
		"a@googlemail.com": "/in/a",
		"a@company.com":    "/in/a",
		"a.b@notgmail.com": "/in/a.b",
	} {
		if got := MountFolder("/in", email); got != want {
			t.Errorf("MountFolder(%q) = %q, want %q", email, got, want)
		}
	}
}
