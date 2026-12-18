package contentsource

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

type Options struct {
	Drive  *driveapi.Client
	Store  *database.Store
	Seals  *encryption.Policy
	Limits *quota.Quota
	Clock  clock.Clock
	Log    *slog.Logger
}

type Source struct {
	opt  Options
	gone goneRevisions
}

func New(o Options) *Source {
	return &Source{opt: o, gone: goneRevisions{ids: map[string]*Reading{}, held: map[string]string{}}}
}

func (s *Source) Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	size, err := s.sealedSize(id)
	switch {
	case err != nil:
		return err
	case size > 0:
		return s.downloadSealed(ctx, sealed{id: id, rev: rev, size: size}, off, length, sink)
	}
	return s.downloadOpen(ctx, id, rev, off, length, sink)
}

func (s *Source) Revision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	size, err := s.sealedSize(id)
	switch {
	case err != nil:
		return err
	case size > 0:
		return s.downloadSealed(ctx, sealed{id: id, rev: rev, size: size, exact: true}, off, length, sink)
	}
	return s.opt.Drive.StreamRevision(ctx, id, rev, off, length, sink)
}

func (s *Source) sealedSize(id string) (int64, error) {
	it, err := s.opt.Store.ByID(id)
	if err != nil {
		return 0, fmt.Errorf("read whether the file is sealed in Drive: %w", err)
	}
	return it.SealSize, nil
}

func (s *Source) downloadOpen(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	if s.heldRevision(id, rev) {
		rev = ""
	}
	var err error
	if rev != "" {
		took := false
		err = s.opt.Drive.StreamRevision(ctx, id, rev, off, length, func(b []byte) error {
			took = true
			return sink(b)
		})

		if !took && errors.Is(err, driveerrors.ErrRevisionRefused) {
			s.revisionRefused(id, rev, err)
			rev = ""
		}
	}
	if rev == "" {
		err = s.opt.Drive.Stream(ctx, id, off, length, sink)
	}
	if rev != "" && (errors.Is(err, driveerrors.ErrNoRevision) || errors.Is(err, driveerrors.ErrNotFound)) {
		s.revisionGone(id, rev)
	}
	s.opt.Limits.NoteDownload(id, err)
	return err
}
