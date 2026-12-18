package contentcache

import (
	"os"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type slots Cache

func (c *Cache) Slots() *slots { return (*slots)(c) }

func (s *slots) Path(id string) string { return (*Cache)(s).path(id) }

func (s *slots) Create(id string) (*os.File, error) {
	fd, _, err := (*Cache)(s).dl.openForWrite((*Cache)(s).path(id), diskio.Background)
	return fd, err
}

func (s *slots) Clear(id string, who diskio.Who) error {
	c := (*Cache)(s)
	if err := mkdirSynced(filepath.Dir(c.path(id)), who); err != nil {
		return err
	}
	c.ev.takePath(c.path(id))
	return nil
}

func (s *slots) Mark(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.ev.made[id]
	s.ev.made[id] = true
	return was
}

func (s *slots) Unmark(id string) {
	s.mu.Lock()
	delete(s.ev.made, id)
	s.mu.Unlock()
}

func (s *slots) Bar(id string) {
	s.mu.Lock()
	s.ev.barred[id] = true
	s.mu.Unlock()
}

func (s *slots) Hold(outer bool, inos ...stored.Ino) *actionqueue.Ticket {
	return (*Cache)(s).act(outer, actionqueue.Invalidate, inos...)
}

func (s *slots) Load(ino stored.Ino) error {
	_, err := (*Cache)(s).dl.current(ino)
	return err
}

func (s *slots) Replace(gone stored.Ino, as string) error {
	return (*Cache)(s).ev.replace(gone, as, nil, false)
}
