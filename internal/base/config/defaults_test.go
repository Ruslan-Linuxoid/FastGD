package config

import (
	"strings"
	"testing"
	"time"
)

func TestAConfigWithoutKeysTakesTheDefaults(t *testing.T) {
	want := Config{
		MountIn:       "/mnt/fastgd",
		CacheDir:      "/var/cache/fastgd",
		TokenFile:     "/var/lib/fastgd/token.json",
		TransferTime:  10 * time.Second,
		PrefetchShare: 0.125,
		FileMode:      DefaultFileMode,
		DirMode:       DefaultDirMode,
		Places:        DefaultPlaces,
	}
	for name, text := range map[string]string{"empty": "", "comments only": "# mount_in = \"/mnt/x\"\n"} {
		c, err := Parse(text)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if *c != want {
			t.Fatalf("%s: got %+v, want %+v", name, *c, want)
		}
	}
}

func TestAKeySetWinsOverItsDefault(t *testing.T) {
	c, err := Parse("mount_in = \"/srv/drive\"\ncache_size = \"20G\"\nuid = 1000\ngid = 1001\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.MountIn != "/srv/drive" || c.CacheDir != DefaultCacheDir || c.TokenFile != DefaultTokenFile {
		t.Fatalf("paths %q, %q, %q", c.MountIn, c.CacheDir, c.TokenFile)
	}
	if c.CacheSize != 20<<30 {
		t.Fatalf("cache_size %d", c.CacheSize)
	}
	if !c.HasOwner || c.UID != 1000 || c.GID != 1001 {
		t.Fatalf("owner %v %d:%d", c.HasOwner, c.UID, c.GID)
	}
}

func TestUIDAndGIDGoTogether(t *testing.T) {
	for text, key := range map[string]string{"uid = 1000\n": "gid", "gid = 1000\n": "uid"} {
		_, err := Parse(text)
		if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "together") {
			t.Errorf("%q: got %v, want an error of %s", text, err, key)
		}
	}
}
