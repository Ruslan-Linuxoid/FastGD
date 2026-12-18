package driveupload

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
)

const statusResumeIncomplete = 308

type Progress struct {
	Confirmed int64
	Done      *driveapi.File
}

func (c *Client) StartCreate(
	ctx context.Context, id, name, parent, mimeType string, modified time.Time, size int64, opts ...Option,
) (string, error) {
	return c.startSession(ctx, http.MethodPost, "/upload/drive/v3/files",
		withOptions(newItem(id, name, parent, mimeType, modified), opts), mimeType, size, id)
}

func (c *Client) StartUpdate(
	ctx context.Context, id, mimeType string, modified time.Time, size int64, opts ...Option,
) (string, error) {
	return c.startSession(ctx, http.MethodPatch, "/upload/drive/v3/files/"+url.PathEscape(id),
		withOptions(&drive.File{ModifiedTime: contentStamp(modified)}, opts), mimeType, size, id)
}

func (c *Client) startSession(
	ctx context.Context, method, path string, item *drive.File, mimeType string, size int64, id string,
) (string, error) {
	what := "start the upload of " + id
	body, err := json.Marshal(item)
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	var loc string
	err = c.api.Upload(ctx, func(base string, do func(*http.Request) (*http.Response, error)) error {
		req, err := http.NewRequestWithContext(ctx, method, base+path+"?uploadType=resumable", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		req.Header.Set("X-Upload-Content-Type", mimeType)
		req.Header.Set("X-Upload-Content-Length", strconv.FormatInt(size, 10))
		resp, err := do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if err := googleapi.CheckResponse(resp); err != nil {
			return err
		}
		loc = resp.Header.Get("Location")
		return nil
	})
	if driveerrors.HasCode(err, http.StatusConflict) {
		return "", driveerrors.ErrExists
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	if loc == "" {
		return "", fmt.Errorf("%s: no session address in the answer", what)
	}
	return loc, nil
}

func (c *Client) SendChunk(ctx context.Context, session string, off, n, size int64, body io.Reader) (Progress, error) {
	var p Progress
	err := c.api.Chunk(ctx, session, func(do func(*http.Request) (*http.Response, error)) (err error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, session, body)
		if err != nil {
			return err
		}
		req.ContentLength = n
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", off, off+n-1, size))
		p, err = progress(do, req)
		return err
	})
	if err != nil && !errors.Is(err, driveerrors.ErrSessionGone) {
		return Progress{}, fmt.Errorf("upload chunk at %d: %w", off, err)
	}
	return p, err
}

func (c *Client) UploadStatus(ctx context.Context, session string, size int64) (Progress, error) {
	var p Progress
	err := c.api.Ask(ctx, session, func(do func(*http.Request) (*http.Response, error)) (err error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, session, http.NoBody)
		if err != nil {
			return err
		}
		req.Header.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
		p, err = progress(do, req)
		return err
	})
	if err != nil && !errors.Is(err, driveerrors.ErrSessionGone) {
		return Progress{}, fmt.Errorf("upload status: %w", err)
	}
	return p, err
}

func progress(do func(*http.Request) (*http.Response, error), req *http.Request) (Progress, error) {
	resp, err := do(req)
	if err != nil {
		return Progress{}, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case statusResumeIncomplete:
		confirmed, err := confirmedBytes(resp.Header.Get("Range"))
		if err != nil {
			return Progress{}, err
		}
		return Progress{Confirmed: confirmed}, nil
	case http.StatusNotFound, http.StatusGone:
		return Progress{}, driveerrors.ErrSessionGone
	}
	if err := googleapi.CheckResponse(resp); err != nil {
		if sessionOver(resp.StatusCode) {
			return Progress{}, fmt.Errorf("%w: %w", driveerrors.ErrSessionRefused, err)
		}
		return Progress{}, err
	}
	var f drive.File
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		return Progress{}, err
	}
	done, err := driveapi.FileOf(&f)
	if err != nil {
		return Progress{}, err
	}
	return Progress{Done: &done}, nil
}

func sessionOver(status int) bool {
	if driveerrors.PassesWithRetry(status) {
		return false
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return false
	}
	return status >= 400 && status < 500
}

func confirmedBytes(h string) (int64, error) {
	if h == "" {
		return 0, nil
	}
	spec, ok := strings.CutPrefix(h, "bytes=0-")
	if !ok {
		return 0, fmt.Errorf("bad Range %q", h)
	}
	last, err := strconv.ParseInt(spec, 10, 64)
	if err != nil || last < 0 {
		return 0, fmt.Errorf("bad Range %q", h)
	}
	return last + 1, nil
}
