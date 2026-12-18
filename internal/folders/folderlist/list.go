package folderlist

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

type State string

const (
	Bound State = "bound"

	Pending State = "pending"

	Ignored State = "ignored"

	NotApproved State = "not approved"

	NotBound State = "not bound"
)

type Mode string

const (
	Stream Mode = ""

	Download Mode = "download"

	Backup Mode = "backup"

	Mirror Mode = "mirror"
)

func (m Mode) Name() string {
	if m == Stream {
		return "stream"
	}
	return string(m)
}

type Row struct {
	Folder string `json:"folder"`

	Target string `json:"target"`
	Mode   Mode   `json:"mode,omitempty"`

	Sealed bool `json:"sealed,omitempty"`

	ToStream bool `json:"toStream,omitempty"`

	Step string `json:"step,omitempty"`

	Over  bool  `json:"over,omitempty"`
	State State `json:"state"`

	Reason string `json:"reason,omitempty"`
}

const ListFile = "mounts.json"

func Load(dir string) ([]Row, error) {
	path := filepath.Join(dir, ListFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var rows []Row
	if err == nil {
		err = json.Unmarshal(data, &rows)
	}
	if err != nil {
		return nil, fmt.Errorf("the list of bindings %s cannot be read: %w; "+
			"delete the file and restart the daemon to start the list anew, and its bindings are lost", path, err)
	}
	return rows, nil
}

func Save(dir string, rows []Row) error {
	data, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return err
	}
	return durable.WriteFile(filepath.Join(dir, ListFile), append(data, '\n'))
}
