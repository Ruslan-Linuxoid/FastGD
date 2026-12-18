package upload

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type resumeUpload struct {
	it      stored.Item
	st      *editstate.State
	snap    snapshot
	create  bool
	ses     stored.Session
	p       driveupload.Progress
	tail    sealed
	renewed bool
	stalls  int
}

func (f *transfer) resumeStep(ctx, traced context.Context, u *resumeUpload) error {
	if u.st.Outdated(u.snap.gen) {
		return errOutdated
	}
	if err := f.sealWhenDue(u); err != nil {
		return err
	}
	next, err := f.nextProgress(ctx, traced, u)
	switch {
	case errors.Is(err, driveerrors.ErrSessionGone):
		return f.sessionGone(traced, u, err)
	case err != nil:
		return err
	}
	return u.advance(next)
}

func (f *transfer) sealWhenDue(u *resumeUpload) error {
	if u.tail.bytes != nil || u.p.Confirmed < tailFrom(u.snap.size) {
		return nil
	}
	var err error
	if u.tail, err = f.seal(u.st, u.snap); err != nil {
		return err
	}
	return traceSent(f.seals.Kept, u.snap, u.tail.sum.MD5)
}

func (f *transfer) nextProgress(ctx, traced context.Context, u *resumeUpload) (driveupload.Progress, error) {
	next, err := f.sendChunk(ctx, u.ses.Address, u.p.Confirmed, u.snap, u.tail)
	if errors.Is(err, driveerrors.ErrUploadLimit) || errors.Is(err, driveerrors.ErrStorageFull) {

		return next, err
	}
	if err != nil && !errors.Is(err, driveerrors.ErrSessionGone) && ctx.Err() == nil {
		next, err = f.sender.UploadStatus(traced, u.ses.Address, u.snap.size)
	}
	return next, err
}

func (f *transfer) sessionGone(traced context.Context, u *resumeUpload, err error) error {
	if u.renewed || errors.Is(err, driveerrors.ErrSessionRefused) {

		if cerr := f.rows.clearUploadSession(u.it.Ino); cerr != nil {
			return cerr
		}
		return err
	}

	u.renewed = true
	f.log.Info("Drive forgot the upload session, the upload starts again", "id", u.it.ID)
	ses, err := f.newSession(traced, u.it, u.st, u.snap, u.create)
	if err != nil {
		return err
	}
	u.ses, u.p, u.stalls = ses, driveupload.Progress{}, 0
	return nil
}

func (u *resumeUpload) advance(next driveupload.Progress) error {
	if next.Done == nil && next.Confirmed <= u.p.Confirmed {
		if u.stalls++; u.stalls == maxStalls {
			return fmt.Errorf("drive took no byte of %d chunks in a row at %d", maxStalls, u.p.Confirmed)
		}
	} else {
		u.stalls = 0
	}
	u.p = next
	return nil
}
