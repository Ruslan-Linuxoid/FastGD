package foldercopy

import (
	"errors"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type kept struct {
	seen

	ID string `json:"id,omitempty"`

	Drive string `json:"drive,omitempty"`

	MD5 string `json:"md5,omitempty"`

	Content  string `json:"content,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
	Dir      bool   `json:"dir,omitempty"`
}

type former struct {
	seen

	From     string `json:"from"`
	Path     string `json:"path"`
	To       string `json:"to"`
	Version  string `json:"version"`
	ReadOnly bool   `json:"readOnly"`
	Dir      bool   `json:"dir"`
}

func loadKept(dir string, r folderlist.Row, sealed bool) (map[string]kept, error) {
	out, err := readKept(dir, r)
	if sealed {
		return out, err
	}
	for key, k := range out {
		if k.Content == "" && !k.Dir {
			k.Content = k.MD5
			out[key] = k
		}
	}
	return out, err
}

func sealedFolder(folders Mount, r folderlist.Row) bool {
	return folders == nil || folders.SealedBy(r.Folder) != ""
}

func readKept(dir string, r folderlist.Row) (map[string]kept, error) {
	file := folderlist.StateFile(dir, r.Target)
	if _, err := os.Stat(file); err == nil {
		return folderlist.LoadState[kept](file)
	}
	old, err := folderlist.LoadState[former](formerFile(dir, r))
	if err != nil {
		return nil, err
	}
	out := make(map[string]kept, len(old))
	for key, f := range old {
		k := kept{seen: f.seen, MD5: f.Version, ReadOnly: f.ReadOnly, Dir: f.Dir}
		switch r.Mode {
		case folderlist.Download:

			k.ID, k.Drive = key, f.From
			key = f.Path
		case folderlist.Backup:
			k.Drive = f.To
		case folderlist.Mirror, folderlist.Stream:
		}
		if k.Drive == key {
			k.Drive = ""
		}
		out[key] = k
	}
	return out, nil
}

func formerFile(dir string, r folderlist.Row) string {
	return folderlist.FormerStateFile(dir, r.Target, r.Mode)
}

func saveKept(dir string, r folderlist.Row, items map[string]kept) error {
	if err := folderlist.SaveState(folderlist.StateFile(dir, r.Target), items); err != nil {
		return err
	}
	if err := os.Remove(formerFile(dir, r)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (k kept) inDrive(key string) string {
	if k.Drive != "" {
		return k.Drive
	}
	return key
}

var errLinkSkipped = errors.New("a symbolic link stays out of Drive")
