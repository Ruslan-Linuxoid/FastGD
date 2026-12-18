package cacheroom

import (
	"path/filepath"
	"strings"
)

const shardLen = 2

func PathIn(dir, id string) string {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\\x00") {
		return filepath.Join(dir, "\x00")
	}
	return filepath.Join(dir, id[:min(shardLen, len(id))], id)
}
