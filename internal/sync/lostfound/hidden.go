package lostfound

import "context"

type move struct {
	was string

	why string

	hidden string
}

type hiddenKey struct{}

func WithHidden(ctx context.Context, hidden error) context.Context {
	return context.WithValue(ctx, hiddenKey{}, hidden.Error())
}

func hiddenOf(ctx context.Context) string {
	h, _ := ctx.Value(hiddenKey{}).(string)
	return h
}
