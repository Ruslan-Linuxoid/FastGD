package kernelview

import "sync"

type Kind int

const (
	Entry Kind = iota
	Attrs
	Content
)

type Note struct {
	Kind Kind
	Ino  uint64
	Name string
}

type Told struct {
	Notes []Note
	done  chan struct{}
	once  *sync.Once
}

func (t Told) Done() { t.once.Do(func() { close(t.done) }) }

func (v *View) Listen() { v.listening.Store(true) }

func (v *View) Next() (Told, bool) {
	select {
	case t := <-v.out:
		return t, true
	case <-v.stopped:
		return Told{}, false
	}
}

func (v *View) Stop() { v.stop.Do(func() { close(v.stopped) }) }

func (v *View) pass(notes []Note) {
	if len(notes) == 0 || !v.listening.Load() {
		return
	}
	if hold := v.hold.Load(); hold != nil {
		_ = (*hold)(NoteStep)
	}
	t := Told{Notes: notes, done: make(chan struct{}), once: &sync.Once{}}
	select {
	case v.out <- t:
	case <-v.stopped:
		return
	}
	select {
	case <-t.done:
	case <-v.stopped:
	}
}
