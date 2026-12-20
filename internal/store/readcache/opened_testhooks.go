//go:build testhooks

package readcache

import (
	"path/filepath"
	"sync"
)

var opened sync.Map

func (l *Listing) Opened(path string) { opened.Store(filepath.Clean(path), l) }

func Forget(path string) {
	if l, ok := opened.Load(filepath.Clean(path)); ok {
		if l, ok := l.(*Listing); ok {
			l.Writes.Add(1)
		}
	}
}
