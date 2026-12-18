package driveapi

import (
	"context"
	"errors"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"io"
	"math"
	"net/http"

	"google.golang.org/api/googleapi"
)

const maxResumes = 5

const streamChunk = 64 << 10

func (c *Client) stalled(err error) error {
	c.t.link.Note(driveerrors.Offline)
	return err
}

func (c *Client) Stream(ctx context.Context, id string, off, length int64, sink func([]byte) error) error {
	return c.stream(ctx, id, off, length, sink, func(ctx context.Context, rng string) (*http.Response, error) {

		call := c.t.svc.Files.Get(id).AcknowledgeAbuse(true).SupportsAllDrives(true).Context(ctx)
		call.Header().Set("Range", rng)
		return call.Download()
	})
}

type media func(ctx context.Context, rng string) (*http.Response, error)

const toEnd = int64(math.MaxInt64)

func upTo(length, off, total int64) int64 {
	if length == toEnd && total >= 0 {
		return total - off
	}
	return length
}

func (c *Client) stream(
	ctx context.Context, what string, off, length int64, sink func([]byte) error, from media,
) error {
	if length <= 0 {
		return nil
	}
	buf := make([]byte, min(length, streamChunk))
	var got int64
	total := int64(-1)
	for cuts := 0; got < length; {
		n, size, err := c.streamFrom(ctx, what, from, off+got, length-got, total, buf, sink)
		total = size
		got += n
		length = upTo(length, off, total)
		if err == nil {

			continue
		}
		if !errors.Is(err, driveerrors.ErrCut) || cuts == maxResumes || ctx.Err() != nil {
			return err
		}
		cuts++
	}
	return nil
}

func (c *Client) streamFrom(
	ctx context.Context, what string, from media, off, length, total int64, buf []byte, sink func([]byte) error,
) (int64, int64, error) {
	resp, err := get(ctx, c.t, costDownload, func() (*http.Response, error) {
		return from(ctx, rangeOf(off, length))
	})
	if length == toEnd && endsAt(err, off) {
		return 0, off, nil
	}
	if err != nil {
		return 0, total, downloadErr(what, off, err)
	}
	defer resp.Body.Close()
	size, given, err := answeredRange(what, resp, off, length)
	if err != nil {
		return 0, total, err
	}
	if total, err = sizeOf(what, size, total, off, length); err != nil {
		return 0, total, err
	}
	sent, err := c.copyBody(ctx, what, resp.Body, buf, off, given, sink)
	if err == nil && total < 0 && length == toEnd {

		total = off + sent
	}
	return sent, total, err
}

func rangeOf(off, length int64) string {
	if length == toEnd {
		return fmt.Sprintf("bytes=%d-", off)
	}
	return fmt.Sprintf("bytes=%d-%d", off, off+length-1)
}

func sizeOf(what string, size, total, off, length int64) (int64, error) {
	if size < 0 {
		return total, nil
	}
	if total >= 0 && size != total {
		return total, fmt.Errorf("download %s: size changed from %d to %d mid-download", what, total, size)
	}
	if off+length > size && length != toEnd {
		return size, fmt.Errorf("download %s: the file ends at %d, before %d", what, size, off+length)
	}
	return size, nil
}

func endsAt(err error, off int64) bool {
	var ge *googleapi.Error
	if !errors.As(err, &ge) || ge.Code != http.StatusRequestedRangeNotSatisfiable {
		return false
	}
	var total int64
	n, serr := fmt.Sscanf(ge.Header.Get("Content-Range"), "bytes */%d", &total)
	return n == 1 && serr == nil && total == off
}

func answeredRange(what string, resp *http.Response, off, length int64) (size, given int64, err error) {
	given = length
	switch {
	case resp.StatusCode == http.StatusPartialContent:
		from, to, t, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || from != off {
			return 0, 0, fmt.Errorf(downloadAt+"bad Content-Range %q", what, off, resp.Header.Get("Content-Range"))
		}
		return t, min(length, to-from+1), nil
	case resp.StatusCode == http.StatusOK && off == 0:
		return resp.ContentLength, given, nil
	default:

		return 0, 0, fmt.Errorf(downloadAt+"status %d without the range", what, off, resp.StatusCode)
	}
}

func (c *Client) copyBody(
	ctx context.Context, what string, body io.Reader, buf []byte, off, given int64, sink func([]byte) error,
) (int64, error) {
	var sent int64
	for sent < given {
		n, rerr := body.Read(buf[:min(int64(len(buf)), given-sent)])
		if n > 0 {
			c.t.bytes.Add(int64(n))
			if err := throttle(ctx, c.t.down, n); err != nil {
				return sent, downloadErr(what, off+sent, err)
			}
			if err := sink(buf[:n]); err != nil {
				return sent, err
			}
			sent += int64(n)
		}
		if rerr != nil {
			return sent, c.readEnd(what, off+sent, rerr, sent < given && given != toEnd)
		}
	}
	return sent, nil
}

func (c *Client) readEnd(what string, off int64, rerr error, short bool) error {
	switch {
	case errors.Is(rerr, driveerrors.ErrStalled):
		return c.stalled(downloadErr(what, off, driveerrors.ErrStalled))
	case errors.Is(rerr, io.EOF) && short:
		return downloadErr(what, off, driveerrors.ErrCut)
	case errors.Is(rerr, io.EOF):
		return nil
	default:
		return downloadErr(what, off, fmt.Errorf("%w: %w", driveerrors.ErrCut, rerr))
	}
}

func parseContentRange(h string) (from, to, total int64, ok bool) {
	if n, err := fmt.Sscanf(h, "bytes %d-%d/%d", &from, &to, &total); n != 3 || err != nil || to < from {
		return 0, 0, 0, false
	}
	return from, to, total, true
}

const downloadAt = "download %s at %d: "

func downloadErr(what string, off int64, err error) error {
	return fmt.Errorf(downloadAt+"%w", what, off, err)
}
