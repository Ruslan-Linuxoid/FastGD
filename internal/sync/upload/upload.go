package upload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (f *transfer) uploadFile(ctx context.Context, t *actionqueue.Ticket, it stored.Item) error {
	if err := f.edits.Bases.FillBase(ctx, it); err != nil {
		return err
	}
	st, gen, size, mtime := f.edits.Keeper.Snap(it)

	if err := f.edits.Flush(it.ID); err != nil {
		return err
	}
	fd, err := f.local.OpenLocal(it.ID)
	if err != nil {
		return err
	}
	defer fd.Close()
	snap, err := f.sealedSnapshot(it, st, snapshot{id: it.ID, gen: gen, size: size, mtime: mtime, fd: fd, open: size})
	if err != nil {
		return ignoreOutdated(err)
	}
	defer f.dropSealed(snap, fd)
	rf, sent, sentMeta, err := f.sendContent(ctx, it, st, snap, !it.RExists)
	if errors.Is(err, driveerrors.ErrExists) {
		prior, priorMeta, done, perr := f.takePriorCreate(ctx, t, it, st, snap)
		if done {
			return perr
		}
		it.Mime = prior.MimeType
		it.RName, it.RParent, it.RTrashed = priorMeta.Name, priorMeta.Parent, priorMeta.Trashed
		rf, sent, sentMeta, err = f.sendContent(ctx, it, st, snap, false)
	}
	if errors.Is(err, errOutdated) {
		return nil
	}
	if err != nil {
		return err
	}
	if rf, err = f.withMD5(ctx, rf); err != nil {
		return err
	}
	f.limits.CountUpload(size)
	f.limits.AcceptedBytes(size)
	return f.recordSent(ctx, t, st, snap, editstate.Upload{Item: it, Gen: gen, Size: size, Remote: snap.remote(rf),
		SentMD5: sent.MD5, SentHash: snap.sentHash(sent), SentMeta: sentMeta})
}

func ignoreOutdated(err error) error {
	if errors.Is(err, errOutdated) {
		return nil
	}
	return err
}

func (f *transfer) takePriorCreate(
	ctx context.Context, t *actionqueue.Ticket, it stored.Item, st *editstate.State, snap snapshot,
) (prior *driveapi.File, priorMeta stored.Sent, done bool, err error) {
	prior, priorMeta, err = f.existing(ctx, it.ID)
	if err != nil {
		return nil, stored.Sent{}, true, err
	}
	if filetree.ItemOf(*prior, f.log).Kind != drivekinds.KindFile {

		f.log.Warn("the fileId of a file made here holds an item of another kind in Drive", "id", it.ID, "name", it.Name,
			"type", prior.MimeType)
		err = f.conflicts.Lost().Shelve(ctx, it, prior, "",
			"an item of another kind turned up under the fileId of this file in Drive")
		return prior, priorMeta, true, err
	}
	if prior.Size != snap.size {
		return prior, priorMeta, false, nil
	}

	if sum, serr := localcontent.Sums(snap.fd, snap.size); serr == nil && sum.MD5 == prior.MD5 {
		f.limits.CountUpload(snap.open)
		f.limits.AcceptedBytes(snap.open)
		err = f.recordSent(ctx, t, st, snap, editstate.Upload{Item: it, Gen: snap.gen, Size: snap.open,
			Remote:  snap.remote(prior),
			SentMD5: sum.MD5, SentHash: snap.sentHash(sum), SentMeta: priorMeta})
		return prior, priorMeta, true, err
	}
	return prior, priorMeta, false, nil
}

func (f *transfer) withMD5(ctx context.Context, rf *driveapi.File) (*driveapi.File, error) {
	if rf.MD5 != "" {
		return rf, nil
	}
	got, err := f.drive.Get(ctx, rf.ID)
	if err != nil {
		return rf, fmt.Errorf("the md5 of the upload: %w", err)
	}
	return got, nil
}

func (f *transfer) sendContent(
	ctx context.Context, it stored.Item, st *editstate.State, snap snapshot, create bool,
) (*driveapi.File, localcontent.Sum, stored.Sent, error) {
	if snap.size >= f.sessionThreshold() {
		return f.sendResumable(ctx, it, st, snap, create)
	}

	var b *sealedBody
	var outdated atomic.Bool
	body := func() io.Reader {
		b = &sealedBody{st: st, snap: snap, sum: localcontent.NewSummer(), outdated: &outdated, seals: f.seals.Kept}
		return b
	}
	var rf *driveapi.File
	var err error
	if create {
		rf, err = f.sender.CreateFile(ctx, it.ID, it.Name, it.Parent, newMime(it), snap.mtime, snap.size, body,
			snap.opts...)
	} else {
		rf, err = f.sender.UpdateContent(ctx, it.ID, it.Mime, snap.mtime, snap.size, body, snap.opts...)
	}
	if outdated.Load() {

		return nil, localcontent.Sum{}, stored.Sent{}, errOutdated
	}
	if err != nil {
		return nil, localcontent.Sum{}, stored.Sent{}, err
	}
	return rf, b.sum.Sum(), sentBy(it, create, snap.mtime), nil
}
