package localcontent

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

func MD5(fd *os.File, size int64) (string, error) {

	h := md5.New()
	if _, err := io.Copy(h, io.NewSectionReader(fd, 0, size)); err != nil {
		return "", fmt.Errorf("md5 of the local content: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
