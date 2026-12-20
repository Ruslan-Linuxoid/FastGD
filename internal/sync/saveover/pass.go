package saveover

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Recorder interface {
	Swap(ctx context.Context, src, target stored.Item, wait bool, opened func(stored.Ino) bool,
		rows func(src, target stored.Item) error) (done bool, why string, err error)
}

type Shown interface {
	Local(change func(database.Visible) error, items ...stored.Item) error
}

type Opened interface {
	Opened(ino stored.Ino) bool
}

type Pass struct {
	Store    *database.Store
	Recorder Recorder
	Shown    Shown
	Handles  Opened
	Log      *slog.Logger

	Tries *Tries
}

func (w Pass) Finish(ctx context.Context) {
	waits, err := Waits(w.Store.Read())
	if err != nil {
		w.Log.Warn("the swaps that wait", "err", err)
		return
	}
	why, failed := map[stored.Ino]string{}, map[stored.Ino]error{}
	for src, target := range waits {
		var err error
		if why[src], err = w.one(ctx, src, target); err != nil {
			failed[src] = err
		}
	}
	if err := w.Tries.Tried(w.Log, w.Store, waits, why, failed); err != nil {
		w.Log.Warn("the swaps that wait", "err", err)
	}
}

func (w Pass) one(ctx context.Context, srcIno, targetIno stored.Ino) (why string, err error) {
	src, target, still, err := w.files(srcIno, targetIno)
	if err != nil {
		return "", err
	}
	err = w.Shown.Local(func(v database.Visible) error {
		done := false
		if still {
			done, why, err = w.Recorder.Swap(ctx, src, target, false, w.Handles.Opened,
				func(src, target stored.Item) error {
					return Waited(v, src, target)
				})
		}
		if done || why != "" || err != nil {
			return err
		}
		return Drop(v, srcIno)
	}, src, target)
	return why, err
}

func (w Pass) files(srcIno, targetIno stored.Ino) (src, target stored.Item, still bool, err error) {
	if src, err = w.Store.ByIno(srcIno); err != nil && !errors.Is(err, database.ErrNotFound) {
		return src, target, false, err
	}
	if target, err = w.Store.ByIno(targetIno); err != nil && !errors.Is(err, database.ErrNotFound) {
		return src, target, false, err
	}
	still = src.Ino == srcIno && target.Ino == targetIno && !src.Trashed && Swappable(src, target)
	return src, target, still, nil
}

func Swappable(src, target stored.Item) bool {
	return src.Kind == drivekinds.KindFile && target.Kind == drivekinds.KindFile && target.RExists &&
		!target.LocalOnly() && !target.Denied.Has(drivekinds.DenyModify)
}
