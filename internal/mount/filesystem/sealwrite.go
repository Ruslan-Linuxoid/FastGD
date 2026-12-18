package filesystem

import (
	"context"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const markWait = 8 * time.Second

func (f *FS) SealFolder(id string) error {
	if f.ReadOnly() {
		return driveerrors.ErrReadOnly
	}
	ctx, cancel := context.WithTimeout(context.Background(), markWait)
	defer cancel()
	return f.seals.Mark(ctx, f.opt.Drive, id)
}

func (f *FS) SealedBy(id string) string { return f.seals.SealedBy(stored.Item{Parent: id}) }

func (f *FS) SwitchSeal(id string, on bool) error {
	if f.ReadOnly() {
		return driveerrors.ErrReadOnly
	}
	ctx, cancel := context.WithTimeout(context.Background(), markWait)
	defer cancel()
	if err := f.changes.SwitchSeal(ctx, id, on); err != nil {
		return err
	}
	if err := f.look.killed(SealWalkStep); err != nil {
		return err
	}
	f.changes.ResealSwitched(context.Background())
	return nil
}

const SealWalkStep = "seal-walk"
