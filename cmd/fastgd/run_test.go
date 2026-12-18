package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheFlagWriteGoesOverTheConfig(t *testing.T) {
	const base = "mount_in = \"/mnt\"\ncache_dir = \"/var/cache/fastgd\"\ncache_size = \"1G\"\n" +
		"client_id_file = \"/c.json\"\ntoken_file = \"/t.json\"\nuid = 1000\ngid = 1000\n"
	for _, tc := range []struct {
		config string
		flags  []string
		want   bool
	}{
		{"", nil, false},
		{"", []string{"--write"}, true},
		{"write = true\n", nil, true},
		{"write = true\n", []string{"--write=false"}, false},
		{"write = false\n", []string{"-write"}, true},
	} {
		path := filepath.Join(t.TempDir(), "fastgd.toml")
		if err := os.WriteFile(path, []byte(base+tc.config), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, _, err := runConfig(append([]string{"-config", path}, tc.flags...))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Write != tc.want {
			t.Errorf("config %q, flags %q: Write %v, want %v", tc.config, tc.flags, cfg.Write, tc.want)
		}
	}
}
