package conflicts

import (
	"cmp"
	"context"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (c *Resolver) ownUpload(ctx context.Context, it stored.Item, rf *driveapi.File) (bool, error) {
	if whole, err := c.wholeBase(ctx, it); err != nil || !whole {
		return false, err
	}
	st, gen, size, _ := c.edits.Keeper.Snap(it)
	if t, ok := c.seals.Traced(it.ID); ok {
		return c.tracedUpload(st, it, rf, t, gen, size)
	}
	return c.sameContent(st, it, rf, gen, size)
}

func (c *Resolver) sameContent(st *editstate.State, it stored.Item, rf *driveapi.File, gen, size int64) (
	bool, error,
) {
	wantSize, wantMD5, ok := c.versionOf(it, gen, rf)
	if !ok || size != wantSize {
		return false, nil
	}
	fd, err := c.local.OpenLocal(it.ID)
	if err != nil {
		return false, err
	}
	sent, err := localcontent.Sums(fd, size)
	fd.Close()
	if err != nil {
		return false, err
	}
	if wantMD5 != "" && sent.MD5 != wantMD5 {
		return false, nil
	}
	remote := filetree.RemoteOf(rf)
	if rf.Seal != nil {
		remote.OpenMD5 = sent.MD5
	}
	c.log.Info("Drive holds an upload the database did not record: it is recorded", "id", it.ID, "name", it.Name)

	return true, c.edits.Recorder.Record(st, editstate.Upload{Item: it, Gen: gen, Size: size, Remote: remote,
		SentMD5: rf.MD5, SentHash: sent.Hash, SentMeta: filetree.SentOf(rf)})
}

func (c *Resolver) tracedUpload(st *editstate.State, it stored.Item, rf *driveapi.File, t encryption.Trace,
	gen, size int64,
) (bool, error) {
	if rf.Size != t.Size || rf.MD5 != t.MD5 {
		return false, nil
	}
	upGen := t.Gen
	if gen == t.Gen {

		same, err := sameAsTraced(c.local, it, t, size)
		if err != nil {
			return true, err
		}
		if !same {
			upGen = -1

			c.seals.Drop(it.ID, t.Gen)
		}
	}
	remote := filetree.RemoteOf(rf)
	if rf.Seal != nil {
		remote.OpenMD5 = t.OpenMD5
	}
	c.log.Info("Drive holds an upload the database did not record: it is recorded", "id", it.ID, "name", it.Name)
	if err := c.edits.Recorder.Record(st, editstate.Upload{Item: it, Gen: upGen, Size: t.Open, Remote: remote,
		SentMD5: rf.MD5, SentMeta: filetree.SentOf(rf)}); err != nil {
		return true, err
	}
	if err := c.killed(stepOwnRecorded); err != nil {
		return true, err
	}

	c.seals.Sent(it.ID, t.Gen)
	return true, nil
}

func sameAsTraced(local *localcontent.Content, it stored.Item, t encryption.Trace, size int64) (bool, error) {
	if size != t.Open {
		return false, nil
	}
	fd, err := local.OpenLocal(it.ID)
	if err != nil {
		return false, err
	}
	defer fd.Close()
	sum, err := localcontent.MD5(fd, size)
	return sum == cmp.Or(t.OpenMD5, t.MD5), err
}

func (c *Resolver) wholeBase(ctx context.Context, it stored.Item) (bool, error) {
	if it.Base == 0 {
		return true, nil
	}
	lacks, err := c.edits.Bases.LacksBase(ctx, localedits.Local{Ino: it.Ino, ID: it.ID})
	return !lacks, err
}

func (c *Resolver) versionOf(it stored.Item, gen int64, rf *driveapi.File) (int64, string, bool) {
	if rf.Seal == nil {
		return rf.Size, rf.MD5, true
	}
	return rf.Seal.Size, "", c.seals.Kept(it.ID, gen) == rf.MD5
}
