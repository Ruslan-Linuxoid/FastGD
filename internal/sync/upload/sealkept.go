package upload

import (
	"cmp"
	"context"
	"crypto/md5"
	"encoding/hex"
	"io"
	"os"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (s snapshot) remote(rf *driveapi.File) stored.Remote {
	r := filetree.RemoteOf(rf)
	if r.SealSize > 0 {
		r.OpenMD5 = s.openMD5
	}
	return r
}

func traceSent(seals *encryption.Seals, snap snapshot, md5 string) error {
	return seals.Trace(snap.id, encryption.Trace{Gen: snap.gen, Size: snap.size, MD5: md5, Open: snap.open,
		OpenMD5: cmp.Or(snap.openMD5, md5)})
}

func (f *transfer) dropSealed(snap snapshot, plain *os.File) {
	if snap.fd != plain {
		snap.fd.Close()
	}
}

func (f *transfer) recordSent(
	ctx context.Context, t *actionqueue.Ticket, st *editstate.State, snap snapshot, up editstate.Upload,
) error {
	resealed, err := f.resealedAlike(ctx, up, snap)
	if err != nil {
		return err
	}
	var overtaken *stored.Item
	if err := recording(ctx, t, up.Item.Ino, func() error {
		now, err := f.store.ByIno(up.Item.Ino)
		if err == nil && now.RMD5 != resealed && overtakenBy(up, now) {
			overtaken = &now
			return f.store.Local().MarkCreated(up.Item.Ino, up.Remote, up.SentMeta)
		}
		return f.edits.Recorder.Record(st, up)
	}); err != nil {
		return err
	}
	if overtaken != nil {
		f.seals.Kept.Sent(up.Item.ID, snap.gen)

		return f.restoreTheirs(ctx, up)
	}
	f.seals.Kept.Sent(up.Item.ID, snap.gen)
	if encryption.KindChanged(up.Item, snap.openMD5 != "") {
		f.seals.PurgeLater(up.Item.ID, up.Remote.Rev)
		f.seals.Purge(ctx, f.drive)
	}
	return nil
}

func (f *transfer) resealedAlike(ctx context.Context, up editstate.Upload, snap snapshot) (string, error) {
	if !up.Item.ResealOnly || snap.openMD5 == "" {
		return "", nil
	}
	if now, err := f.store.ByIno(up.Item.Ino); err != nil || !overtakenBy(up, now) {
		return "", nil
	}
	revs, err := f.drive.Revisions(ctx, up.Item.ID)
	if err != nil {
		return "", err
	}
	if i := slices.Index(revs, up.Remote.Rev); i >= 1 {
		return f.sealOf(ctx, up.Item.ID, revs[i-1], snap.openMD5)
	}
	return "", nil
}

func (f *transfer) sealOf(ctx context.Context, id, rev, open string) (string, error) {
	key, err := f.seals.Key()
	if err != nil {
		return "", nil
	}
	tmp, size, err := f.fetchRev(ctx, id, rev)
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	opened, n, err := key.Open(tmp, size)
	if err != nil {
		return "", nil
	}
	if sum, err := md5Of(opened, n); err != nil || sum != open {
		return "", err
	}
	return md5Of(tmp, size)
}

func md5Of(r io.ReaderAt, size int64) (string, error) {
	sum := md5.New()
	if _, err := io.Copy(sum, io.NewSectionReader(r, 0, size)); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
