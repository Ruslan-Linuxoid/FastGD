package drivekinds

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const (
	TopID          = ":top"
	SharedWithMeID = ":shared-with-me"
	SharedDrivesID = ":shared-drives"
)

const (
	MyDriveName      = "My Drive"
	SharedWithMeName = "Shared with me"
	SharedDrivesName = "Shared drives"

	LostName = "Lost and Found (FastGD)"
)

func IsVirtual(id string) bool { return strings.HasPrefix(id, ":") }

const localKeySuffix = ".local"

func NewLocalKey() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]) + localKeySuffix, nil
}

func LocalKeyFor(place string) string {
	sum := sha256.Sum256([]byte(place))
	return hex.EncodeToString(sum[:12]) + localKeySuffix
}

func IsLocalKey(id string) bool { return strings.HasSuffix(id, localKeySuffix) }
