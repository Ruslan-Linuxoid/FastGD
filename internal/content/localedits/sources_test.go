package localedits

import (
	"context"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
)

type sources struct{ version, revision contentcache.Source }

func (s sources) Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return s.version(ctx, id, rev, off, length, sink)
}

func (s sources) Revision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return s.revision(ctx, id, rev, off, length, sink)
}
