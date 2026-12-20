package roothelper

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestTheHelperSumsAFileOfTheMount(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	content := make([]byte, compareUpTo+1)
	content[compareUpTo] = 1
	if err := os.WriteFile(s.source, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(content)
	rep, err := s.th.answer(request{Copy: &copyRequest{Op: sourceSum, Source: s.source}})
	if err != nil || rep.MD5 != hex.EncodeToString(sum[:]) {
		t.Errorf("the file of the mount sums to %q, %v; want the md5 of all of it", rep.MD5, err)
	}
	outside := filepath.Join(s.th.outside, "b.txt")
	if err := os.WriteFile(outside, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if rep, err := s.th.answer(request{Copy: &copyRequest{Op: sourceSum, Source: outside}}); err == nil {
		t.Errorf("a file out of the mount sums to %q", rep.MD5)
	}
}
