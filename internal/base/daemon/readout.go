package daemon

import (
	"context"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon/readout"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

type (
	Status = readout.Status

	Failing = readout.Failing

	LinkedFolder = folderlist.Row
)

const (
	LostName = drivekinds.LostName

	FreeBytesPerDay = quota.FreeBytesPerDay
	FreeUnitsPerDay = quota.FreeUnitsPerDay

	FolderIgnored = folderlist.Ignored
)

var ErrNoAppClient = signin.ErrNoAppClient

func ReadStatus(dir string, now time.Time) (Status, error) {
	db, err := openStatus(dir)
	if err != nil {
		return Status{}, err
	}
	defer db.Close()
	return readout.ReadStatus(db, now.Add(-quota.QuotaWindow))
}

func openStatus(dir string) (*database.ReadOnly, error) {
	db, err := database.OpenReadOnly(filesystem.DBPath(dir))
	if err != nil {
		return nil, fmt.Errorf("%w: the cache is the daemon's, so status runs as the daemon's user or as "+
			"root, and only once the daemon has started", err)
	}
	return db, nil
}

func CacheHeld(dir string) (int64, error) {
	db, err := openStatus(dir)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	return contentcache.Held(db)
}

func StateCopies(dir string) int { return len(recovery.StateCopies(dir)) }

func LinkedFolders(dir string) ([]LinkedFolder, error) { return folderlist.Load(dir) }

func NewSealKey(path string) error { return encryption.Generate(path) }

func SealKeyText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			return line, nil
		}
	}
	return "", fmt.Errorf("%s holds no key", path)
}

type SignedIn = signin.SignedIn

func SignIn(ctx context.Context, clientID, token, listen string, prompts io.Writer, open func(string),
) (SignedIn, error) {
	return signin.SignIn(ctx, clientID, token, listen, prompts, open)
}
