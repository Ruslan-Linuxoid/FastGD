package drivechanges

import (
	"context"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func driveRootChange(ch driveapi.Change) driveapi.Change {
	if ch.Removed {
		return driveapi.Change{FileID: ch.Drive.ID, Removed: true}
	}
	return driveapi.Change{FileID: ch.Drive.ID, File: &driveapi.File{
		ID:       ch.Drive.ID,
		Name:     ch.Drive.Name,
		MimeType: driveapi.MimeFolder,
		Parents:  []string{drivekinds.SharedDrivesID},
		DriveID:  ch.Drive.ID,
		Can:      ch.Drive.Can,
	}}
}

func (f *Changes) driveChanges(ctx context.Context) ([]driveapi.Change, error) {
	drives, err := f.drive.Drives(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]driveapi.Change, 0, len(drives))
	for _, d := range drives {
		out = append(out, driveRootChange(driveapi.Change{Drive: &d}))
	}
	return out, nil
}

func (f *Changes) loadDrives(ctx context.Context) error {
	drives, err := f.driveChanges(ctx)
	if err != nil {
		return err
	}
	_, err = f.applyChanges(ctx, nil, drives, "", nil)
	return err
}

func (f *Changes) rereadDrives(ctx context.Context, t *actionqueue.Ticket, listed map[string]bool, old string) error {
	drives, err := f.driveChanges(ctx)
	if err != nil {
		return err
	}
	for _, d := range drives {
		listed[d.FileID] = true
	}
	_, err = f.applyChanges(ctx, t, drives, old, nil)
	return err
}
