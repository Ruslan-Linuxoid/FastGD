package filesystem

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (f *lookup) roomIn(parent stored.Item, levels int) error {
	failed, err := f.limits.RoomIn(parent, levels)
	if failed != "" {
		return f.eio(failed, err, "id", parent.ID)
	}
	return err
}

func (f *FS) loadQuota() error {
	files, known, err := f.limits.Load()
	if known {
		f.cache.SetDriveFiles(files)
	}
	return err
}

func (f *nodes) StatFs() (total, free int64) { return f.limits.StatFs() }

func (f *FS) reconnected() {
	if err := f.up.Rows().RetryNetFailures(); err != nil {
		f.log.Warn("bring forward the uploads that failed on the network", "err", err)
		return
	}
	f.log.Info("the network is back; the uploads that failed on it go now")
}

type netWatch struct {
	stop chan struct{}
	done chan struct{}
}

func watchNetwork(marks <-chan struct{}, back func()) netWatch {
	w := netWatch{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		for {
			select {
			case <-w.stop:
				return
			case <-marks:
				back()
			}
		}
	}()
	return w
}

func (w netWatch) end() {
	if w.stop == nil {
		return
	}
	close(w.stop)
	<-w.done
}
