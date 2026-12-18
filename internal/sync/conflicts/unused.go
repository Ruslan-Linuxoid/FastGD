package conflicts

import (
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

type unused struct {
	store *database.Store
	cache *contentcache.Cache
	local *localcontent.Content
	edits *localedits.Files
	shown *kernelview.View

	opened interface{ Opened(ino stored.Ino) bool }
	queue  *actionqueue.Queue
	log    *slog.Logger
}

func (u *unused) ForgetUnused(ino stored.Ino) {
	if forgetOne(u, ino) {

		u.DropNotes()
	}
}

func (u *unused) DropNotes() {
	lostfound.DropNotes(u.store, u.log, func(ino stored.Ino) bool { return forgetOne(u, ino) })
}

func forgetOne(u *unused, ino stored.Ino) bool {
	t, _, taken := u.queue.Victim(actionqueue.Conflict, []actionqueue.Object{actionqueue.File(uint64(ino))})
	if !taken {
		return false
	}
	defer t.Done()
	it, ok := forgettable(u.store, ino, u.opened.Opened(ino))
	if !ok {
		return false
	}

	gone := false
	err := u.shown.Made(func(v database.Visible) error {
		return filetree.Change(v, "forget", func(o filetree.Ops) (err error) {
			gone, err = forget(o, it.Ino)
			return err
		})
	})
	if err != nil {
		u.log.Warn("forget a file that never reached Drive", "id", it.ID, "err", err)
		return false
	}
	if !gone {
		return false
	}
	if err := u.edits.Keeper.ForgetContent(it.Ino, it.ID); err != nil {
		u.log.Warn("drop the content of a forgotten file", "id", it.ID, "err", err)
	}
	return true
}

func forgettable(s *database.Store, ino stored.Ino, busy bool) (stored.Item, bool) {
	if busy {
		return stored.Item{}, false
	}
	it, err := s.ByIno(ino)
	return it, err == nil && it.Standing() == stored.GoneUnsent
}
