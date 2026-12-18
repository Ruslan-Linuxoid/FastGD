package folderlist

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

const copiesDir = "copies"

func copiedFile(dir, target string) string {
	sum := sha256.Sum256([]byte(target))
	return filepath.Join(dir, copiesDir, hex.EncodeToString(sum[:8])+".json")
}

func StateFile(dir, target string) string {
	return strings.TrimSuffix(copiedFile(dir, target), ".json") + ".state.json"
}

func mirroredFile(dir, target string) string {
	return strings.TrimSuffix(copiedFile(dir, target), ".json") + ".mirror.json"
}

func backedFile(dir, target string) string {
	return strings.TrimSuffix(copiedFile(dir, target), ".json") + ".backup.json"
}

func LoadState[T any](path string) (map[string]T, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]T{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]T{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

func SaveState[T any](path string, items map[string]T) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return durable.WriteFile(path, data)
}

func FormerStateFile(dir, target string, mode Mode) string {
	switch mode {
	case Backup:
		return backedFile(dir, target)
	case Mirror:
		return mirroredFile(dir, target)
	case Download, Stream:
	}
	return copiedFile(dir, target)
}

func ForgetState(dir, target string) error {
	var all error
	for _, file := range []string{StateFile(dir, target), copiedFile(dir, target), backedFile(dir, target),
		mirroredFile(dir, target)} {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			all = errors.Join(all, err)
		}
	}
	return all
}
