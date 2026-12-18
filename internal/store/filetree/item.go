package filetree

import (
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func ItemOf(df driveapi.File, log *slog.Logger) stored.Item {
	it := stored.Item{
		ID:             df.ID,
		Kind:           drivekinds.KindOf(df.MimeType),
		Mime:           df.MimeType,
		Name:           df.Name,
		Trashed:        df.Trashed,
		Size:           df.Size,
		MD5:            df.MD5,
		Rev:            df.HeadRevision,
		Version:        df.Version,
		Mtime:          df.Modified,
		Ctime:          df.Created,
		ShortcutTarget: df.ShortcutTarget,
		Denied:         DeniedOf(df.Can),
		Shared:         df.Shared,
		NotMine:        df.NotMine,
		SealedFolder:   df.SealedFolder,
	}
	if df.Seal != nil {

		it.Size, it.SealSize = df.Seal.Size, df.Size
	}
	switch {
	case df.DriveID != "" && df.ID == df.DriveID:

		it.Parent = drivekinds.SharedDrivesID
	case len(df.Parents) > 0:
		it.Parent = df.Parents[0]
	case df.Shared:

		it.Parent = drivekinds.SharedWithMeID
	}
	if len(df.Parents) > 1 {

		log.Warn("item has several parents, using the first", "id", df.ID, "parents", df.Parents)
	}
	return it
}

func DeniedOf(can driveapi.Rights) drivekinds.Denied {
	var d drivekinds.Denied
	for _, r := range []struct {
		ok   bool
		deny drivekinds.Denied
	}{
		{can.ModifyContent, drivekinds.DenyModify},
		{can.Trash, drivekinds.DenyTrash},
		{can.Rename, drivekinds.DenyRename},
		{can.Move, drivekinds.DenyMove},
		{can.AddChildren, drivekinds.DenyAddChildren},
		{can.RemoveChildren, drivekinds.DenyRemoveChildren},
		{can.Download, drivekinds.DenyDownload},
		{can.OutOfDrive, drivekinds.DenyOutOfDrive},
	} {
		if !r.ok {
			d |= r.deny
		}
	}
	return d
}

func SentOf(rf *driveapi.File) stored.Sent {
	sent := stored.Sent{Name: rf.Name, Trashed: rf.Trashed, Mtime: rf.Modified}
	if len(rf.Parents) > 0 {
		sent.Parent = rf.Parents[0]
	}
	return sent
}

func RemoteOf(rf *driveapi.File) stored.Remote {
	r := stored.Remote{MD5: rf.MD5, Version: rf.Version, Mime: rf.MimeType, Rev: rf.HeadRevision}
	if rf.Seal != nil {
		r.SealSize = rf.Size
	}
	return r
}
