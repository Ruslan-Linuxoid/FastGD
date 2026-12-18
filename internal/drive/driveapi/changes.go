package driveapi

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/api/drive/v3"
)

type Change struct {
	FileID string

	Removed bool
	File    *File

	Drive *SharedDrive
}

func (c *Client) Changes(ctx context.Context, token string) (changes []Change, next string, more bool, err error) {
	page, err := get(ctx, c.t, costList, func() (*drive.ChangeList, error) {
		list, err := c.t.svc.Changes.List(token).
			IncludeItemsFromAllDrives(true).
			SupportsAllDrives(true).
			IncludeRemoved(true).
			PageSize(int64(c.t.changesPage.get())).
			Fields("nextPageToken,newStartPageToken,changes(changeType,fileId,removed,driveId,drive(" + driveFields +
				"),file(" + fileFields + "))").
			Context(ctx).
			Do()
		c.t.changesPage.answered(err, c.t.link.Clock().Now())
		return list, err
	})
	if err != nil {
		return nil, "", false, fmt.Errorf("changes: %w", err)
	}
	for _, ch := range page.Changes {
		chg, err := changeOf(ch)
		if err != nil {
			return nil, "", false, err
		}
		changes = append(changes, chg)
	}
	switch {
	case page.NewStartPageToken != "":
		return changes, page.NewStartPageToken, false, nil
	case page.NextPageToken == "":
		return nil, "", false, errors.New("changes page without a next token")
	}
	return changes, page.NextPageToken, true, nil
}

func changeOf(ch *drive.Change) (Change, error) {
	if ch.ChangeType == "drive" {
		return driveChange(ch)
	}
	if !ValidID(ch.FileId) {
		return Change{}, badID(ch.FileId)
	}
	chg := Change{FileID: ch.FileId, Removed: ch.Removed || ch.File == nil}
	if !chg.Removed {
		f, err := convert(ch.File)
		if err != nil {
			return Change{}, err
		}
		chg.File = &f
	}
	return chg, nil
}

func driveChange(ch *drive.Change) (Change, error) {
	if !ValidID(ch.DriveId) {
		return Change{}, badID(ch.DriveId)
	}
	if ch.Removed || ch.Drive == nil {
		return Change{Removed: true, Drive: &SharedDrive{ID: ch.DriveId}}, nil
	}
	d := driveOf(ch.Drive)
	d.ID = ch.DriveId
	return Change{Drive: &d}, nil
}
