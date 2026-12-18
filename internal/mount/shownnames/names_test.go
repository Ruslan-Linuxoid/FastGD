package shownnames

import "testing"

func TestNumberedNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dname string
		n     int
		want  string
	}{
		{"IMG.jpg", 1, "IMG (1).jpg"},
		{"IMG.jpg", 12, "IMG (12).jpg"},
		{"a.tar.gz", 2, "a.tar (2).gz"},
		{".bashrc", 1, ".bashrc (1)"},
		{"noext", 1, "noext (1)"},
		{"name.", 1, "name. (1)"},
		{".", 1, ". (1)"},
		{"", 1, "(1)"},
	} {
		if got := Numbered(c.dname, c.n); got != c.want {
			t.Errorf("Numbered(%q, %d) = %q, want %q", c.dname, c.n, got, c.want)
		}
	}
}
