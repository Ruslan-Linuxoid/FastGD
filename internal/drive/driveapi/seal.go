package driveapi

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	drive "google.golang.org/api/drive/v3"
)

type Seal struct {
	Size int64
}

func sealOf(props map[string]string) *Seal {
	if props[drivekinds.SealKey] != drivekinds.SealAge {
		return nil
	}
	size, err := strconv.ParseInt(props[drivekinds.SealSizeKey], 10, 64)
	if err != nil || size < 0 {
		return nil
	}
	return &Seal{Size: size}
}

const (
	sealFolderKey = "fastgdSealFolder"
	sealFolderOn  = "1"
)

const sealWalkKey = "fastgdSealWalk"

func markFolder(f *drive.File, on bool) {
	if on {
		setProp(f, sealFolderKey, sealFolderOn)
		return
	}
	setProp(f, sealFolderKey, "")
}

func setProp(f *drive.File, key, v string) {
	if f.AppProperties == nil {
		f.AppProperties = map[string]string{}
	}
	if v != "" {
		f.AppProperties[key] = v
		return
	}

	f.ForceSendFields = append(f.ForceSendFields, "AppProperties")
	f.NullFields = append(f.NullFields, "AppProperties."+key)
}

func (c *Client) SealWalk(ctx context.Context, id string) (string, error) {
	f, err := get(ctx, c.t, costOther, func() (*drive.File, error) {
		return c.t.svc.Files.Get(id).Fields("appProperties").SupportsAllDrives(true).Context(ctx).Do()
	})
	if err != nil {
		return "", fmt.Errorf("get the mark of a walk of %s: %w", id, err)
	}
	return f.AppProperties[sealWalkKey], nil
}
