package upload

import (
	"bytes"
	"context"
	"io"
	"math"
	"os"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func overtakenBy(up editstate.Upload, now stored.Item) bool {
	return !up.Same && now.RMD5 != up.Item.RMD5 && now.RMD5 != up.Remote.MD5 && now.RVersion < up.Remote.Version
}

const restoresAtMost = 3

func (f *transfer) restoreTheirs(ctx context.Context, up editstate.Upload) error {
	id := up.Item.ID
	revs, err := f.drive.Revisions(ctx, id)
	if err != nil {
		return err
	}
	i := slices.Index(revs, up.Remote.Rev)
	if i < 1 || i != len(revs)-1 {
		return nil
	}
	src, after := revs[i-1], up.Remote.Rev
	for n := 1; ; n++ {
		head, err := f.restoreRev(ctx, up, src)
		if err != nil || head == "" {
			return err
		}
		in, err := f.slippedIn(ctx, id, after, head)
		if err != nil || in == "" {
			return err
		}
		if n == restoresAtMost {
			f.log.Warn("a version from elsewhere written over by a version sent back to Drive stays in its history: "+
				"versions came in while each of the last ones went back", "id", id, "rev", in, "head", head)
			return nil
		}
		src, after = in, head
	}
}

func (f *transfer) slippedIn(ctx context.Context, id, after, head string) (string, error) {
	revs, err := f.drive.Revisions(ctx, id)
	if err != nil {
		return "", err
	}
	a, b := slices.Index(revs, after), slices.Index(revs, head)
	if a < 0 || b-a <= 1 {
		return "", nil
	}
	return revs[b-1], nil
}

func (f *transfer) restoreRev(ctx context.Context, up editstate.Upload, rev string) (string, error) {
	id := up.Item.ID
	tmp, size, err := f.fetchRev(ctx, id, rev)
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	sealed, open, ok := sealedOpenSize(tmp, size)
	if !ok {
		f.log.Warn("a version from elsewhere written over by an upload does not go back to Drive: its seal is cut",
			"id", id, "rev", rev)
		return "", nil
	}
	opt := driveupload.Unsealed()
	if sealed {
		opt = driveupload.Sealed(driveapi.Seal{Size: open})
	}
	body := func() io.Reader { return io.NewSectionReader(tmp, 0, size) }
	sent, err := f.sender.UpdateContent(ctx, id, up.Item.Mime, f.clock.Now(), size, body, opt)
	if err != nil {
		return "", err
	}
	return sent.HeadRevision, nil
}

func (f *transfer) fetchRev(ctx context.Context, id, rev string) (*os.File, int64, error) {
	tmp, err := os.CreateTemp(f.cache.Dir(), contentcache.HeldPrefix+"theirs-")
	if err != nil {
		return nil, 0, err
	}
	var size int64
	err = f.drive.StreamRevision(ctx, id, rev, 0, math.MaxInt64, func(b []byte) error {
		n, werr := tmp.Write(b)
		size += int64(n)
		return werr
	})
	if err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, 0, err
	}
	return tmp, size, nil
}

const (
	ageIntro = "age-encryption.org/v1\n"
	ageMac   = "\n--- "
	ageNonce = 16
	ageChunk = 64 << 10
	ageTag   = 16
)

func sealedOpenSize(r io.ReaderAt, size int64) (sealed bool, open int64, ok bool) {
	head := make([]byte, min(size, ageChunk))
	if _, err := r.ReadAt(head, 0); err != nil && err != io.EOF {
		return false, 0, false
	}
	if !bytes.HasPrefix(head, []byte(ageIntro)) {
		return false, 0, true
	}
	header, ok := ageHeader(head)
	if !ok {
		return true, 0, false
	}
	open, ok = ageOpen(size - header - ageNonce)
	return true, open, ok
}

func ageHeader(head []byte) (int64, bool) {
	mac := bytes.Index(head, []byte(ageMac))
	if mac < 0 {
		return 0, false
	}
	end := bytes.IndexByte(head[mac+len(ageMac):], '\n')
	return int64(mac + len(ageMac) + end + 1), end >= 0
}

func ageOpen(body int64) (int64, bool) {
	full, rest := body/(ageChunk+ageTag), body%(ageChunk+ageTag)
	switch {
	case body < ageTag, rest == 0 && full == 0, rest != 0 && rest < ageTag, rest == ageTag && full > 0:

		return 0, false
	case rest == 0:
		return full * ageChunk, true
	}
	return full*ageChunk + rest - ageTag, true
}
