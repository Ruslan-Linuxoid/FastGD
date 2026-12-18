package modeswitch

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

const sendPasses = 2

var errNotSent = errors.New("the place holds what is not in Drive yet, and a download puts nothing there: " +
	"the mode stays; give the command again once the list shows no failure of the place")

var errMountDown = errors.New("the mount is not up yet")

func (m *Switch) rulesOf(ctx context.Context, r folderlist.Row, mode folderlist.Mode, yield foldercopy.Yield) error {
	if err := m.sentFirst(ctx, r, mode, yield); err != nil {
		return err
	}
	return m.copyToCopy(r, mode)
}

func (m *Switch) sentFirst(ctx context.Context, r folderlist.Row, mode folderlist.Mode,
	yield foldercopy.Yield) error {
	if mode != folderlist.Download || r.Mode == folderlist.Download || r.Mode == folderlist.Stream {
		return nil
	}
	if r.ToStream && slices.Index(SwitchSteps(), r.Step) >= slices.Index(SwitchSteps(), StepEmptying) {
		return nil
	}
	folders := m.c.Mount()
	if folders == nil {
		return errMountDown
	}
	for range sendPasses {
		if m.passOnce(ctx, folders, r, yield) {
			return nil
		}
	}
	return fmt.Errorf("%s: %w", r.Target, errNotSent)
}

func (m *Switch) passOnce(ctx context.Context, folders foldercopy.Mount, r folderlist.Row,
	yield foldercopy.Yield) bool {
	if r.Mode == folderlist.Backup {
		return m.c.BackupOnce(ctx, folders, r, yield)
	}
	return m.c.MirrorOnce(ctx, folders, r, true, yield)
}
