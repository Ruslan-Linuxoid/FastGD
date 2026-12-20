package encryption

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/reseal"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

var (
	errSealForeign = errors.New("a folder of another user, in Shared with me or on a shared drive, is not sealed: " +
		"its owner would get the seal of their files")
	errSealNotEmpty = errors.New("a folder is sealed while it is empty in Drive or all its files are sealed")
	errSealNoKey    = errors.New("a folder is sealed with the key of sealed files only: fastgd seal-key makes it")

	ErrNotFolder = errors.New("not a folder")

	errOwnApp = errors.New("the daemon runs on an app key of your own (client_id_file), which sees no mark to " +
		"seal: folders are sealed and opened by FastGD on the key it comes with")

	errSealedAbove = errors.New("the folder is sealed by the mark of a folder above it, which is the one to unseal")
)

func (p *Policy) Mark(ctx context.Context, drive drive, id string) error {
	switch {
	case p.ownApp:
		return errOwnApp
	case p.key.Load() == nil:
		return fmt.Errorf("%w: %w", errSealNoKey, p.keyErr)
	}
	if err := p.myFolder(id); err != nil {
		return err
	}
	chain, err := filetree.Chain(p.store, id)
	if err != nil {
		return err
	}
	t, err := p.queue.Acquire(ctx, true, actionqueue.SealMark, actionqueue.DriveToken, actionqueue.Subtree(chain...))
	if err != nil {
		return err
	}
	defer t.Done()
	if err := emptyToSeal(openBelow(p.store.Read(), id)); err != nil {
		return err
	}
	return p.set(ctx, drive, id, true)
}

func emptyToSeal(open int, err error) error {
	switch {
	case err != nil:
		return err
	case open > 0:
		return errSealNotEmpty
	}
	return nil
}

func (p *Policy) unmark(ctx context.Context, drive drive, id string) error {
	if p.ownApp {
		return errOwnApp
	}
	marked, err := sealedFolders(p.store.Read())
	if err != nil {
		return err
	}
	if !slices.Contains(marked, id) {
		above, err := p.sealedBy(stored.Item{Parent: id})
		if err == nil && above != "" {
			err = errSealedAbove
		}
		return err
	}
	return p.set(ctx, drive, id, false)
}

func (p *Policy) set(ctx context.Context, drive drive, id string, on bool) error {
	rf, err := drive.UpdateMeta(ctx, id, driveapi.MetaUpdate{SealFolder: &on})
	if err != nil {
		return err
	}
	if err := setSealedFolder(p.store, id, rf.SealedFolder); err != nil {
		return err
	}
	return reseal.CountMark(p.store)
}

func (p *Policy) myFolder(id string) error {
	it, err := p.store.ByID(id)
	if err != nil {
		return err
	}
	if it.Kind != drivekinds.KindDir {
		return ErrNotFolder
	}
	root, err := statekeys.ReadRoot(p.store.Read())
	if err != nil {
		return err
	}
	section, err := filetree.New(p.store).SectionOf(id)
	if err != nil {
		return err
	}
	own, _, err := ownWalk(p.store, id, nil)
	switch {
	case err != nil:
		return err
	case section != root || !own:
		return errSealForeign
	}
	return nil
}
