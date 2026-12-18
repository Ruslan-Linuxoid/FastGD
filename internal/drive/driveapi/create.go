package driveapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"google.golang.org/api/drive/v3"
)

func (c *Client) GenerateIDs(ctx context.Context, n int) ([]string, error) {
	ids, err := get(ctx, c.t, costOtherWrite, func() (*drive.GeneratedIds, error) {
		return c.t.svc.Files.GenerateIds().Count(int64(n)).Space("drive").Type("files").Context(ctx).Do()
	})
	if err != nil {
		return nil, fmt.Errorf("generate ids: %w", err)
	}
	for _, id := range ids.Ids {
		if !ValidID(id) {
			return nil, fmt.Errorf("generate ids: %w", badID(id))
		}
	}
	return ids.Ids, nil
}

func newItem(id, name, parent, mimeType string, modified time.Time) *drive.File {
	return &drive.File{
		Id:           id,
		Name:         name,
		Parents:      []string{parent},
		MimeType:     mimeType,
		ModifiedTime: contentStamp(modified),
	}
}

func stored(f *drive.File, err error, what string) (*File, error) {
	if exists(err) {
		return nil, driveerrors.ErrExists
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	out, err := convert(f)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func exists(err error) bool {
	return driveerrors.HasCode(err, http.StatusConflict)
}

func (c *Client) CreateFolder(ctx context.Context, id, name, parent string, modified time.Time) (*File, error) {
	f, err := get(ctx, c.t, costWrite, func() (*drive.File, error) {
		return c.t.svc.Files.Create(newItem(id, name, parent, MimeFolder, modified)).SupportsAllDrives(true).
			Fields(fileFields).Context(ctx).Do()
	})
	return stored(f, err, "create folder "+id)
}

func stamp(t time.Time) string {
	if t.IsZero() {
		t = time.Unix(0, 0)
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func contentStamp(t time.Time) string {
	if atBound(t) {
		return ""
	}
	return stamp(t)
}
