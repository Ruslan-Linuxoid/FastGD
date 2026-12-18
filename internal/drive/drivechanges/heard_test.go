package drivechanges_test

import (
	"fmt"
	"slices"
	"sync"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type heard struct {
	mu      sync.Mutex
	entries []string
	inodes  []string
}

func (s *stand) listen() *heard {
	h := &heard{}
	s.shown.Listen()
	go func() {
		for {
			told, ok := s.shown.Next()
			if !ok {
				return
			}
			h.mu.Lock()
			for _, n := range told.Notes {
				switch n.Kind {
				case kernelview.Entry:
					h.entries = append(h.entries, fmt.Sprintf("%d/%s", n.Ino, n.Name))
				case kernelview.Attrs, kernelview.Content:
					h.inodes = append(h.inodes, inode(stored.Ino(n.Ino), n.Kind == kernelview.Content))
				}
			}
			h.mu.Unlock()
			told.Done()
		}
	}()
	return h
}

func inode(ino stored.Ino, content bool) string { return fmt.Sprintf("%d content=%v", ino, content) }

func (h *heard) entry(dir stored.Ino, name string) bool {
	synctest.Wait()
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.entries, fmt.Sprintf("%d/%s", dir, name))
}

func (h *heard) of(ino stored.Ino, content bool) bool {
	synctest.Wait()
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.inodes, inode(ino, content))
}
