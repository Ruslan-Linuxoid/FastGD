package upload

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var errNoKey = errors.New("the file is sealed in Drive, and the daemon has no key to open it")

var errMarksUnread = errors.New("the marks to seal are not read from Drive yet: the file goes once the tree is read")

func (f *transfer) sealedSnapshot(it stored.Item, st *editstate.State, snap snapshot) (snapshot, error) {
	if !f.seals.Ready() {
		return snap, errMarksUnread
	}
	seal, unseal, err := f.seals.Sends(it)
	if err != nil {
		return snap, fmt.Errorf("%w: %w", errMarksUnread, err)
	}
	if unseal {
		snap.opts = []driveupload.Option{driveupload.Unsealed()}
	}
	if !seal {
		return snap, nil
	}
	key, err := f.seals.Key()
	if err != nil {
		f.noteNoKey(it.ID)
		return snap, fmt.Errorf("%w: %w", errNoKey, err)
	}
	var outdated atomic.Bool
	body := &sealedBody{st: st, snap: snap, sum: localcontent.NewSummer(), outdated: &outdated}
	openMD5, err := f.seals.Kept.Seal(key, it.ID, snap.gen, body)
	if outdated.Load() {
		err = errOutdated
	}
	if err != nil {
		return snap, err
	}
	fd, size, err := f.seals.Kept.Open(it.ID, snap.gen)
	if err != nil {
		return snap, err
	}
	sealed := snap
	sealed.fd, sealed.size = fd, size
	sealed.opts, sealed.openMD5 = []driveupload.Option{driveupload.Sealed(driveapi.Seal{Size: snap.size})}, openMD5
	sealed.openHash = body.sum.Sum().Hash
	return sealed, nil
}

func (f *transfer) noteNoKey(id string) {
	if err := f.seals.NoteNoKey(f.clock.Now(), id); err != nil {
		f.log.Warn("keep the read of a sealed file without the key", "err", err)
	}
}
