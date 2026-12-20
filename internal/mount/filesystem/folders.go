package filesystem

import (
	"errors"
	"fmt"
	"strings"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const LostFolder = "lost-and-found"

var (
	ErrNotFolder = encryption.ErrNotFolder

	ErrNoFileID = errors.New("the folder is not in Drive yet: try again once it is uploaded")
)

const (
	GoneTrash   = "in Drive's trash"
	GoneDeleted = "deleted in Drive, or gone from My Drive"
)

func (f *FS) FolderAt(path string) (string, error) {
	path = strings.Trim(path, "/")
	if path == drivekinds.LostName {
		return LostFolder, nil
	}
	id := drivekinds.TopID
	if path != "" {
		for name := range strings.SplitSeq(path, "/") {
			it, err := f.store.Lookup(id, name)
			if errors.Is(errno(err), syscall.EIO) {

				return "", fmt.Errorf("%s: %w", path, f.look.eio("find a folder of the mount", err, "path", path))
			}
			if err != nil {
				return "", fmt.Errorf("%s: %w", path, errno(err))
			}
			if it.Kind != drivekinds.KindDir {
				return "", fmt.Errorf("%s: %w", path, ErrNotFolder)
			}
			id = it.ID
		}
	}
	if drivekinds.IsLocalKey(id) {
		return "", fmt.Errorf("%s: %w", path, ErrNoFileID)
	}

	if drivekinds.IsVirtual(id) {
		return "", fmt.Errorf("%s: %w", path, ErrNotFolder)
	}
	return id, nil
}

func (f *FS) Folder(id string) (folderlist.Folder, error) {
	if id == LostFolder {
		return f.lostFolder()
	}
	r, err := database.ReadSnapshot(f.store.db, "folder")
	if err != nil {
		return folderlist.Folder{}, err
	}
	defer r.Rollback()
	it, err := r.Item(id)
	if errors.Is(err, database.ErrNotFound) {
		return folderlist.Folder{Gone: GoneDeleted}, nil
	}
	if err != nil {
		return folderlist.Folder{}, err
	}
	path, err := r.Path(id)
	if errors.Is(err, database.ErrNotShown) {
		return whyNotShown(r, it)
	}
	if err != nil {
		return folderlist.Folder{}, err
	}
	return folderlist.Folder{Path: path, Ino: uint64(it.Ino)}, nil
}

func (f *FS) lostFolder() (folderlist.Folder, error) {
	it, err := f.store.Lookup(drivekinds.TopID, drivekinds.LostName)
	if errors.Is(err, database.ErrNotFound) {
		return folderlist.Folder{Path: drivekinds.LostName}, nil
	}
	if err != nil {
		return folderlist.Folder{}, err
	}
	return folderlist.Folder{Path: drivekinds.LostName, Ino: uint64(it.Ino)}, nil
}

func whyNotShown(r database.Snapshot, it stored.Item) (folderlist.Folder, error) {
	for range drivekinds.WalkDepth {
		if it.Trashed {
			return folderlist.Folder{Gone: GoneTrash}, nil
		}
		if it.Parent == "" {
			break
		}
		above, err := r.Item(it.Parent)
		if errors.Is(err, database.ErrNotFound) {
			break
		}
		if err != nil {
			return folderlist.Folder{}, err
		}
		it = above
	}
	return folderlist.Folder{Gone: GoneDeleted}, nil
}
