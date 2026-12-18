package actionqueue

import (
	"context"
	"testing"
	"testing/synctest"
)

func TestTwoReadsAnewOfAFileBothEnd(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		first := mustGo(t, q, false, ReadAnew, File(1))
		second := later(t, q, false, ReadAnew, File(1))
		apply := func(tk *Ticket) {
			t.Helper()
			err := inTime(t, func() error {
				c, err := tk.Child(context.Background(), Apply, DriveToken, File(1))
				if err == nil {
					c.Done()
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			tk.Done()
		}
		apply(first)
		apply(got(t, second))
	})
}
