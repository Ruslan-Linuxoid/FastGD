package localcontent

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestMD5SumsTheFirstBytes(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	for size, want := range map[int64]string{3: "abc", 6: "abcdef", 10: "abcdef"} {
		sum := md5.Sum([]byte(want))
		if got, err := MD5(fd, size); err != nil || got != hex.EncodeToString(sum[:]) {
			t.Errorf("the md5 of %d bytes: %s, %v; want that of %q", size, got, err, want)
		}
	}
}
