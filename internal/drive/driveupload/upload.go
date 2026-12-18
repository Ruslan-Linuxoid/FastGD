package driveupload

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
)

func newItem(id, name, parent, mimeType string, modified time.Time) *drive.File {
	return &drive.File{
		Id:           id,
		Name:         name,
		Parents:      []string{parent},
		MimeType:     mimeType,
		ModifiedTime: contentStamp(modified),
	}
}

func (c *Client) CreateFile(
	ctx context.Context, id, name, parent, mimeType string, modified time.Time, size int64, content func() io.Reader,
	opts ...Option,
) (*driveapi.File, error) {
	f, err := c.uploadWhole(ctx, http.MethodPost, "/upload/drive/v3/files",
		withOptions(newItem(id, name, parent, mimeType, modified), opts), mimeType, size, content)
	return stored(f, err, "create file "+id)
}

func (c *Client) UpdateContent(
	ctx context.Context, id, mimeType string, modified time.Time, size int64, content func() io.Reader, opts ...Option,
) (*driveapi.File, error) {
	f, err := c.uploadWhole(ctx, http.MethodPatch, "/upload/drive/v3/files/"+url.PathEscape(id),
		withOptions(&drive.File{ModifiedTime: contentStamp(modified)}, opts), mimeType, size, content)
	return stored(f, err, "update content of "+id)
}

func (c *Client) uploadWhole(
	ctx context.Context, method, at string, item *drive.File, mimeType string, size int64, content func() io.Reader,
) (*driveapi.File, error) {
	meta, err := json.Marshal(item)
	if err != nil {
		return nil, err
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	boundary := multipart.NewWriter(io.Discard).Boundary()
	head := "--" + boundary + "\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n" + string(meta) +
		"\r\n--" + boundary + "\r\nContent-Type: " + mimeType + "\r\n\r\n"
	tail := "\r\n--" + boundary + "--\r\n"
	var f drive.File
	err = c.api.Upload(ctx, func(base string, do func(*http.Request) (*http.Response, error)) error {
		media := &contentReader{r: content()}
		req, err := http.NewRequestWithContext(ctx, method, base+at+"?uploadType=multipart",
			io.MultiReader(strings.NewReader(head), media, strings.NewReader(tail)))
		if err != nil {
			return err
		}
		req.ContentLength = int64(len(head)) + size + int64(len(tail))
		req.Header.Set("Content-Type", "multipart/related; boundary="+boundary)
		resp, err := do(req)
		if err == nil {
			defer resp.Body.Close()
		}
		if cerr := media.err.Load(); cerr != nil {

			return *cerr
		}
		if err != nil {
			return err
		}
		if err := googleapi.CheckResponse(resp); err != nil {
			return err
		}
		return json.NewDecoder(resp.Body).Decode(&f)
	})
	if err != nil {
		return nil, err
	}
	out, err := driveapi.FileOf(&f)
	return &out, err
}

func stored(f *driveapi.File, err error, what string) (*driveapi.File, error) {
	if driveerrors.HasCode(err, http.StatusConflict) {
		return nil, driveerrors.ErrExists
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return f, nil
}

type contentReader struct {
	r   io.Reader
	err atomic.Pointer[error]
}

func (c *contentReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil && err != io.EOF {
		c.err.Store(&err)
	}
	return n, err
}

func stamp(t time.Time) string {
	if t.IsZero() {
		t = time.Unix(0, 0)
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func contentStamp(t time.Time) string {
	if atBound(t) {
		return ""
	}
	return stamp(t)
}
