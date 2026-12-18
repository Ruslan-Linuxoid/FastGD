package driveapi

import (
	"context"
	"errors"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"net/http"
	"strings"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
)

type revisions struct{ t *transport }

func revisionErr(id, rev string, err error) error {
	if driveerrors.HasCode(err, http.StatusNotFound) {
		err = goneOf(err)
	}
	return fmt.Errorf("revision %s of %s: %w", rev, id, err)
}

func goneOf(err error) error {
	gerr, ok := errors.AsType[*googleapi.Error](err)
	if ok && strings.HasPrefix(gerr.Message, "File not found") {
		return driveerrors.ErrNotFound
	}
	return driveerrors.ErrNoRevision
}

func (c *revisions) RevisionKept(ctx context.Context, id, rev string) (bool, error) {
	r, err := get(ctx, c.t, costOther, func() (*drive.Revision, error) {
		return c.t.svc.Revisions.Get(id, rev).Fields("keepForever").Context(ctx).Do()
	})
	if err != nil {
		return false, revisionErr(id, rev, err)
	}
	return r.KeepForever, nil
}

func (c *revisions) KeepRevision(ctx context.Context, id, rev string, keep bool) error {
	_, err := get(ctx, c.t, costOtherWrite, func() (*drive.Revision, error) {
		return c.t.svc.Revisions.Update(id, rev, &drive.Revision{KeepForever: keep,
			ForceSendFields: []string{"KeepForever"}}).
			Fields("keepForever").Context(ctx).Do()
	})
	if err != nil {
		return revisionErr(id, rev, err)
	}
	return nil
}

func (c *Client) StreamRevision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	err := c.stream(ctx, id+" revision "+rev, off, length, sink, func(ctx context.Context, rng string) (*http.Response,
		error) {
		call := c.t.svc.Revisions.Get(id, rev).AcknowledgeAbuse(true).Context(ctx)
		call.Header().Set("Range", rng)
		return call.Download()
	})
	switch {
	case driveerrors.HasCode(err, http.StatusNotFound):
		return fmt.Errorf("%w: %w", goneOf(err), err)
	case refusedForRights(err):
		return fmt.Errorf("%w: %w", driveerrors.ErrRevisionRefused, err)
	}
	return err
}

func refusedForRights(err error) bool {
	gerr, ok := errors.AsType[*googleapi.Error](err)
	return ok && gerr.Code == http.StatusForbidden && (driveerrors.HasReason(gerr, "downloadRestrictedForRevision") ||
		driveerrors.HasReason(gerr, "download_restricted_for_revision") ||
		driveerrors.HasReason(gerr, "insufficientFilePermissions"))
}

func (c *revisions) Revisions(ctx context.Context, id string) ([]string, error) {
	var ids []string
	page := ""
	for {
		list, err := get(ctx, c.t, costOther, func() (*drive.RevisionList, error) {
			call := c.t.svc.Revisions.List(id).Fields("nextPageToken", "revisions(id)").Context(ctx)
			if page != "" {

				call = call.PageToken(page)
			}
			return call.Do()
		})
		if driveerrors.HasCode(err, http.StatusNotFound) {
			err = driveerrors.ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("revisions of %s: %w", id, err)
		}
		for _, r := range list.Revisions {
			ids = append(ids, r.Id)
		}
		if page = list.NextPageToken; page == "" {
			return ids, nil
		}
	}
}

func (c *revisions) DeleteRevision(ctx context.Context, id, rev string) error {
	_, err := get(ctx, c.t, costOtherWrite, func() (struct{}, error) {
		return struct{}{}, c.t.svc.Revisions.Delete(id, rev).Context(ctx).Do()
	})
	if err == nil {
		return nil
	}
	if err = revisionErr(id, rev, err); errors.Is(err, driveerrors.ErrNoRevision) {
		return nil
	}
	return err
}
