//go:build testhooks

package localedits

import (
	"bytes"
	"context"
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestChangeOfAStateBeingForgottenIsKept(t *testing.T) {
	k := open(t)
	content := bytes.Repeat([]byte("0123456789"), 500)
	it := k.created(t, "id-a", "a.bin", content)
	if out := k.uploaded(t, it); out != outCleaned {
		t.Fatalf("the upload ended as %v", out)
	}
	it = k.item(t, it.Ino)
	truncateWhileItsStateIsForgotten(t, k, it)
	if size, _, ok := k.Keeper.Seen(it.Ino); !ok || size != 1000 {
		t.Fatalf("after the truncation the file shows %d bytes, changed here: %v", size, ok)
	}
	if now := k.item(t, it.Ino); !now.Dirty || now.Size != 1000 || k.Keeper.Bytes() != 1000 {
		t.Fatalf("the database holds the file dirty %v with %d bytes, and %d bytes wait", now.Dirty, now.Size,
			k.Keeper.Bytes())
	}

	if got := k.whole(t, it.Ino); !bytes.Equal(got, content[:1000]) {
		t.Fatalf("the file reads %d bytes, other than the 1000 it was cut to", len(got))
	}
	if out := k.uploaded(t, k.item(t, it.Ino)); out != outCleaned || k.Keeper.Bytes() != 0 {
		t.Fatalf("the upload of the cut file ended as %v, with %d bytes waiting", out, k.Keeper.Bytes())
	}
}

func truncateWhileItsStateIsForgotten(t *testing.T, k kept, it stored.Item) {
	t.Helper()

	found := k.Keeper.State(it)
	found.Mu.Lock()
	waits := make(chan struct{})
	var once sync.Once
	k.Keeper.OnFound(func(st *editstate.State) {
		if st == found {
			once.Do(func() { close(waits) })
		}
	})
	done := make(chan error, 1)
	go func() { done <- k.Changes.Truncate(context.Background(), it, 1000) }()
	<-waits
	k.Keeper.Unlist(it.Ino)
	found.Released = true
	found.Mu.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
