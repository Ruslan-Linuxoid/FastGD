package roothelper

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestACheckedCopyOfAnotherContentGoesNowhere(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.put(t, map[string]string{"a.txt": "mine"})
	for _, c := range []struct {
		content, want string
	}{{"the version of Drive", "mine"}, {"drive", "drive"}} {
		sum := md5.Sum([]byte(c.content))
		_, _, err := s.th.copyStep(copyRequest{Op: copyFile, Root: s.place, Rel: "a.txt", Source: s.source,
			MD5: hex.EncodeToString(sum[:]), Check: true, Replace: true})
		if (err != nil) != (c.want == "mine") || err != nil && !strings.Contains(err.Error(), "another content") {
			t.Fatalf("a checked copy of the md5 of %q failed with %v", c.content, err)
		}
		got, rerr := os.ReadFile(filepath.Join(s.place, "a.txt"))
		names, _ := os.ReadDir(s.place)
		if rerr != nil || string(got) != c.want || len(names) != 1 {
			t.Fatalf("the place holds %q, %v and %d files after a copy of the md5 of %q; want %q alone",
				got, rerr, len(names), c.content, c.want)
		}
	}
}
