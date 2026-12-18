package localedits

import (
	"context"
)

func (m *Bases) ReadLocal(ctx context.Context, l Local, p []byte, off int64) (int, error) {
	return m.work.ReadLocal(ctx, l, p, off)
}

func (m *Bases) LacksBase(ctx context.Context, l Local) (bool, error) {
	return m.work.LacksBase(ctx, l)
}
