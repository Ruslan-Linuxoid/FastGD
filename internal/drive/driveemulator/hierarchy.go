package driveemulator

import (
	"net/http"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

const (
	driveMaxChildren = 500000
	driveMaxDepth    = 100
)

func (e *store) overHierarchy(parent string, folder bool) *refusal {
	children, depth := e.Limits.Hierarchy()
	children = orDrive(children, driveMaxChildren)
	if parent != e.root && childCount(e.files, parent) >= children {
		return &refusal{http.StatusForbidden, "numChildrenInNonRootLimitExceeded",
			"The limit for this folder's number of children (files and folders) has been exceeded."}
	}
	depth = orDrive(depth, driveMaxDepth)
	if folder && e.files[parent].DriveID == "" && level(e.files, e.root, parent)+1 > depth {
		return &refusal{http.StatusForbidden, "myDriveHierarchyDepthLimitExceeded",
			"The number of nested folders in My Drive has exceeded the limit."}
	}
	return nil
}

func orDrive(limit, drive int) int {
	if limit == 0 {
		return drive
	}
	return limit
}

func childCount(files map[string]*File, id string) int {
	n := 0
	for _, f := range files {
		for _, p := range f.Parents {
			if p == id {
				n++
			}
		}
	}
	return n
}

func level(files map[string]*File, root, id string) int {
	n := 0
	for f := files[id]; f != nil && f.ID != root && n < drivekinds.WalkDepth && len(f.Parents) > 0; n++ {
		f = files[f.Parents[0]]
	}
	return n
}
