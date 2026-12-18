package driveapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"google.golang.org/api/drive/v3"
)

func (c *Client) Upload(ctx context.Context,
	send func(base string, do func(*http.Request) (*http.Response, error)) error) error {

	return c.t.do(ctx, costUpload, func() error { return send(c.t.uploadBase, c.t.sender(ctx, true)) })
}

func (c *Client) Chunk(ctx context.Context, session string,
	send func(do func(*http.Request) (*http.Response, error)) error) error {
	if !c.t.trusted(session) {
		return driveerrors.ErrSessionNotOfDrive
	}

	return c.t.once(ctx, costChunk, func() error { return send(c.t.sender(ctx, false)) })
}

func (c *Client) Ask(ctx context.Context, session string,
	send func(do func(*http.Request) (*http.Response, error)) error) error {
	if !c.t.trusted(session) {
		return driveerrors.ErrSessionNotOfDrive
	}

	return c.t.do(ctx, costOtherWrite, func() error { return send(c.t.sender(ctx, false)) })
}

func (c *transport) sender(ctx context.Context, fields bool) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		if fields {
			q := req.URL.Query()
			q.Set("fields", fileFields)
			q.Set("supportsAllDrives", "true")
			req.URL.RawQuery = q.Encode()
		}
		if req.Body != nil && req.Body != http.NoBody {
			req.Body = io.NopCloser(c.throttled(ctx, req.Body))
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, withoutURL(err)
		}

		if loc := resp.Header.Get("Location"); loc != "" && !c.trusted(loc) {
			resp.Body.Close()
			return nil, fmt.Errorf("%w: the session address in the answer is not one of Drive",
				driveerrors.ErrRedirectAway)
		}
		return resp, nil
	}
}

func FileOf(f *drive.File) (File, error) { return convert(f) }

func withoutURL(err error) error {
	if uerr, ok := errors.AsType[*url.Error](err); ok {
		return &url.Error{Op: uerr.Op, URL: "the upload session", Err: uerr.Err}
	}
	return err
}
