package conflicts

import (
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type viewRecords struct {
	filetree.Tree

	t       *testing.T
	stopped atomic.Bool
}

func (r *viewRecords) ByID(id string) (stored.Item, error) {
	if r.stopped.Load() {
		r.t.Errorf("the view reads %s after its stop", id)
	}
	return r.Tree.ByID(id)
}

func (r *viewRecords) stop(v *kernelview.View) {
	v.Wait()
	v.Stop()
	r.stopped.Store(true)
}
