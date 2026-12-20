package encryption

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/reseal"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type drive interface {
	Get(ctx context.Context, id string) (*driveapi.File, error)
	Revisions(ctx context.Context, id string) ([]string, error)
	DeleteRevision(ctx context.Context, id, rev string) error
	UpdateMeta(ctx context.Context, id string, u driveapi.MetaUpdate) (*driveapi.File, error)
}

type Policy struct {
	Kept  *Seals
	store *database.Store

	key atomic.Pointer[Key]

	keyErr error

	ownApp bool

	fieldsMark string
	log        *slog.Logger

	told refusals

	queue *actionqueue.Queue

	listMu sync.Mutex

	cannot sync.Map

	polled atomic.Bool
}

type Access struct {
	Key    *Key
	KeyErr error
	OwnApp bool
}

func NewPolicy(
	store *database.Store, a Access, queue *actionqueue.Queue, cacheDir, fieldsMark string, log *slog.Logger,
) (*Policy, error) {
	if a.Key == nil && a.KeyErr == nil {
		a.KeyErr = ErrNoKey
	}
	if a.Key != nil {
		if err := store.DeleteState(statekeys.SealRefused); err != nil {
			log.Warn("forget the reads of sealed files without the key", "err", err)
		}
	}
	if queue == nil {
		return nil, errors.New("no action queue")
	}

	if _, err := reseal.KeepMachine(store); err != nil {
		return nil, fmt.Errorf("keep the id of this machine: %w", err)
	}
	p := &Policy{Kept: newSeals(cacheDir), store: store, keyErr: a.KeyErr,
		ownApp: a.OwnApp,
		queue:  queue, fieldsMark: fieldsMark, log: log}
	p.key.Store(a.Key)
	return p, nil
}

func (p *Policy) Key() (*Key, error) {
	if k := p.key.Load(); k != nil {
		return k, nil
	}
	return nil, p.keyErr
}

func (p *Policy) Ready() bool {
	read, err := statekeys.ReadWith(p.store.Read(), p.fieldsMark)
	return p.polled.Load() && err == nil && read
}

func (p *Policy) Polled() { p.polled.Store(true) }

func (p *Policy) PollFailed() { p.polled.Store(false) }

func (p *Policy) Marked() []string {
	if p.ownApp {
		return nil
	}
	ids, err := sealedFolders(p.store.Read())
	if err != nil {
		p.log.Warn("read the folders marked to seal", "err", err)
	}
	return ids
}

func (p *Policy) RefusedWrite(it stored.Item) string {
	mark := p.SealedBy(it)
	switch {
	case mark != "" && p.key.Load() == nil:
		return mark
	case mark != "" || it.SealSize == 0 || nearest(p.store, it.Parent, p.Switching()) != "":
		return ""
	}
	return it.Parent
}

func (p *Policy) RefusedCreate(parent string) string {
	if p.key.Load() != nil {
		return ""
	}
	return p.SealedBy(stored.Item{Parent: parent})
}

func (p *Policy) NoteNoKey(at time.Time, id string) error {
	return p.store.SetState(statekeys.SealRefused, stamps.Of(at, id))
}

func (p *Policy) ReadRootMark(ctx context.Context, drive drive, rootID string) error {
	rf, err := drive.Get(ctx, rootID)
	if err != nil {
		return err
	}
	return setSealedFolder(p.store, rootID, rf.SealedFolder)
}

func (p *Policy) KeepRootMark(rootID string, rf *driveapi.File) {
	if rf == nil {
		return
	}
	if err := setSealedFolder(p.store, rootID, rf.SealedFolder); err != nil {
		p.log.Warn("keep the mark to seal of the root of My Drive", "err", err)
	}
}

func (p *Policy) SealedBy(it stored.Item) string {
	mark, err := p.sealedBy(it)
	if err != nil {
		p.log.Warn("read the marks to seal above an item", "id", it.ID, "err", err)
	}
	return mark
}

func (p *Policy) sealedBy(it stored.Item) (string, error) {
	if it.Shared || p.ownApp {
		return "", nil
	}
	folders, err := sealedFolders(p.store.Read())
	if err != nil || len(folders) == 0 {
		return "", err
	}
	own, mark, err := ownWalk(p.store, it.Parent, folders)
	if err != nil || !own {
		return "", err
	}
	return mark, nil
}

func lines(store *database.Store, key statekeys.Key) []string {
	v, _, err := store.GetState(key)
	if err != nil || v == "" {
		return nil
	}
	return strings.Split(v, "\n")
}

func ownWalk(store *database.Store, id string, folders []string) (own bool, mark string, err error) {
	for depth := 0; id != "" && depth <= drivekinds.WalkDepth; depth++ {
		if mark == "" && slices.Contains(folders, id) {
			mark = id
		}
		dir, err := store.ByID(id)
		switch {
		case errors.Is(err, database.ErrNotFound):
			return true, mark, nil
		case err != nil:
			return false, mark, err
		case dir.Shared || dir.NotMine:
			return false, mark, nil
		}
		id = dir.Parent
	}

	return id == "", mark, nil
}

func nearest(store *database.Store, id string, folders []string) string {
	if len(folders) == 0 {
		return ""
	}
	for depth := 0; id != "" && depth <= drivekinds.WalkDepth; depth++ {
		if slices.Contains(folders, id) {
			return id
		}
		dir, err := store.ByID(id)
		if err != nil {
			return ""
		}
		id = dir.Parent
	}
	return ""
}
