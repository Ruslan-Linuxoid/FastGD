package fuseserver

import (
	"github.com/hanwen/go-fuse/v2/fuse"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
)

const tellers = 64

func Tell(srv *fuse.Server, view *kernelview.View) {
	tellWith(view, func(n kernelview.Note) { notify(srv, n) })
}

func tellWith(view *kernelview.View, tell func(kernelview.Note)) {
	view.Listen()
	slots := make(chan struct{}, tellers)
	go func() {
		for {
			t, ok := view.Next()
			if !ok {
				return
			}
			slots <- struct{}{}
			go func() {
				defer func() { <-slots }()
				defer t.Done()
				for _, n := range t.Notes {
					tell(n)
				}
			}()
		}
	}()
}

func notify(srv *fuse.Server, n kernelview.Note) {
	switch n.Kind {
	case kernelview.Entry:
		srv.EntryNotify(n.Ino, n.Name)
	case kernelview.Attrs:

		srv.InodeNotify(n.Ino, -1, 0)
	case kernelview.Content:

		srv.InodeNotify(n.Ino, 0, 0)
	}
}
