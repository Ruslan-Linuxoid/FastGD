package localedits

import (
	"context"
	"errors"
	"testing"
)

func TestATakeFailsUnlessItsOwnBoundRanOut(t *testing.T) {
	t.Parallel()
	other := errors.New("the queue stopped")
	for name, c := range map[string]struct {
		gone bool
		err  error
		want error
	}{
		"its bound":      {false, context.DeadlineExceeded, nil},
		"caller stopped": {true, context.Canceled, context.Canceled},
		"other failure":  {false, other, other},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		if c.gone {
			cancel()
		}
		got := stopped(ctx, c.err)
		cancel()
		if !errors.Is(got, c.want) || (c.want == nil) != (got == nil) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
