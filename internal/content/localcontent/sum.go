package localcontent

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"

	"github.com/cespare/xxhash/v2"
)

type Sum struct {
	MD5  string
	Hash uint64
}

type Summer struct {
	md5 hash.Hash
	xx  *xxhash.Digest
}

func NewSummer() *Summer {

	return &Summer{md5: md5.New(), xx: xxhash.New()}
}

func (s *Summer) Write(p []byte) (int, error) {
	s.md5.Write(p)
	_, _ = s.xx.Write(p)
	return len(p), nil
}

func (s *Summer) Sum() Sum {
	return Sum{MD5: hex.EncodeToString(s.md5.Sum(nil)), Hash: s.xx.Sum64()}
}

func Sums(fd *os.File, size int64) (Sum, error) {
	s := NewSummer()
	if _, err := io.Copy(s, io.NewSectionReader(fd, 0, size)); err != nil {
		return Sum{}, fmt.Errorf("sums of the local content: %w", err)
	}
	return s.Sum(), nil
}

func Hash(fd *os.File, size int64) (uint64, error) {
	h := xxhash.New()
	if _, err := io.Copy(h, io.NewSectionReader(fd, 0, size)); err != nil {
		return 0, fmt.Errorf("XXH64 of the local content: %w", err)
	}
	return h.Sum64(), nil
}
