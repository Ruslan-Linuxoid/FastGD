package quota

import (
	"container/list"
	"sync"
	"time"
)

const (
	refusalEvery = 10 * time.Minute

	refusalsKept = 1024
)

type Refusal struct{ ID, Right, What string }

type refused struct {
	Refusal

	told    time.Time
	repeats int
}

type refusals struct {
	mu sync.Mutex

	order *list.List
	byKey map[Refusal]*list.Element
}

func newRefusals() *refusals {
	return &refusals{order: list.New(), byKey: map[Refusal]*list.Element{}}
}

func (r *refusals) tell(key Refusal, now time.Time) (bool, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if el, ok := r.byKey[key]; ok {
		r.order.MoveToFront(el)
		p, _ := el.Value.(*refused)
		if now.Sub(p.told) < refusalEvery {
			p.repeats++
			return false, 0
		}
		n := p.repeats
		p.told, p.repeats = now, 0
		return true, n
	}
	r.byKey[key] = r.order.PushFront(&refused{Refusal: key, told: now})
	if r.order.Len() > refusalsKept {
		last := r.order.Remove(r.order.Back())
		p, _ := last.(*refused)
		delete(r.byKey, p.Refusal)
	}
	return true, 0
}

func (q *Quota) WarnRefused(key Refusal, msg string, kv ...any) {
	tell, repeats := q.told.tell(key, q.clock.Now())
	if !tell {
		return
	}
	if repeats > 0 {
		kv = append(kv, "repeats", repeats)
	}
	q.log.Warn(msg, kv...)
}
