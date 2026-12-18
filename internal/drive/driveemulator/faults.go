package driveemulator

import "sync/atomic"

type faults struct {
	fault atomic.Pointer[func(step, name string, page int) int] `testhook:"New"`
}

const (
	stepListPage = "list page"

	stepMediaCut = "media cut"

	stepUpload = "upload"
)

func (e *faults) over(step string, fn func(name string, page int) int) {
	prev := e.fault.Load()
	fault := func(at, name string, page int) int {
		if at == step {
			return fn(name, page)
		}
		if prev == nil {
			return 0
		}
		return (*prev)(at, name, page)
	}
	e.fault.Store(&fault)
}

func (e *faults) hook(step, name string, page int) int {
	if f := e.fault.Load(); f != nil {
		return (*f)(step, name, page)
	}
	return 0
}
