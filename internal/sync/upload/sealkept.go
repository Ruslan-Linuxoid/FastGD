package upload

import (
	"cmp"
	"context"
	"os"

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
	var overtaken *stored.Item
	if err := recording(ctx, t, up.Item.Ino, func() error {
		now, err := f.store.ByIno(up.Item.Ino)
		if err == nil && overtakenBy(up, now) {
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
