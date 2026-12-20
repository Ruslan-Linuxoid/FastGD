package roothelper

import (
	"crypto/md5"
	"encoding/hex"
	"io"
)

const sourceSum = "source-sum"

func (h *helper) sumSource(source string) (string, error) {
	mp, err := h.mountOf(source)
	if err != nil {
		return "", err
	}
	h.mountPoint = mp
	f, err := h.openSourceFile(source)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := md5.New()
	if _, err := io.Copy(sum, pulsing{f, h.pulse}); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
