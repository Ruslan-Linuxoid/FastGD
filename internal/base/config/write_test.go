package config

import "testing"

func TestTheDaemonWritesOnlyByTheKeyWrite(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{{"", false}, {"write = true\n", true}, {"write = false\n", false}} {
		c, err := Parse(valid + tc.line)
		if err != nil {
			t.Fatal(err)
		}
		if c.Write != tc.want {
			t.Errorf("with %q: Write %v, want %v", tc.line, c.Write, tc.want)
		}
	}
}
