package actionqueue

import "slices"

func (q *Queue) fits(t *Ticket) bool {
	if r := resourceOf(t.kind); r != noResource && q.used[r] >= limits[r] {
		return false
	}
	return q.blocker(t) == nil
}

func (q *Queue) blocker(t *Ticket) *Ticket {
	objs := t.objs
	beyond := false
	for _, o := range objs {
		if !o.onFile() {
			beyond = true
			continue
		}
		if s := q.files[o.ino]; s != nil {
			for _, r := range s.ts {
				if q.against(t, r) {
					return r
				}
			}
		}
	}
	if beyond {
		for _, r := range q.others {
			if q.against(t, r) {
				return r
			}
		}
	}
	return nil
}

func (q *Queue) against(t, r *Ticket) bool {
	return r != t && !kin(t, r) && clashes(t.kind, t.objs, r.kind, r.objs)
}

func (q *Queue) waitedFor(t *Ticket) bool {
	return q.firstWaiter(t) != nil
}

func (q *Queue) firstWaiter(t *Ticket) *Ticket {
	for _, w := range q.waiting {
		if w.seq >= t.seq && t.seq != 0 {
			break
		}
		if w != t && !kin(t, w) && clashes(t.kind, t.objs, w.kind, w.objs) {
			return w
		}
	}
	return nil
}

func (q *Queue) grantable(t *Ticket) bool {
	return q.fits(t) && (t.parent != nil || q.firstWaiter(t) == nil)
}

func (q *Queue) pump() {
	q.lift()
	for len(q.waiting) > 0 {
		t := q.next()
		if t == nil {
			break
		}
		q.unwait(t)
		q.run(t)
		close(t.ready)
		q.lift()
	}
	if q.isIdle() {
		for _, ch := range q.idle {
			close(ch)
		}
		q.idle = q.idle[:0]
	}
}

func (q *Queue) next() *Ticket {
	var best *Ticket
	for _, w := range q.waiting {
		if (best == nil || w.rank() > best.rank()) && q.grantable(w) {
			best = w
		}
	}
	return best
}

func (q *Queue) lift() {
	for _, t := range q.lifted {
		t.lifted = false
	}
	clear(q.lifted)
	q.lifted = q.lifted[:0]
	inner := slices.ContainsFunc(q.waiting, func(e *Ticket) bool { return !e.outer })
	for _, w := range q.waiting {
		if !w.outer && !w.lifted {
			continue
		}
		for _, o := range w.objs {
			q.liftOn(w, o)
		}
		if inner {
			q.liftBefore(w)
		}
	}
}

func (q *Queue) liftBefore(w *Ticket) {
	for _, e := range q.waiting {
		if e.seq >= w.seq {
			return
		}
		if !e.outer && !e.lifted && !kin(w, e) && clashes(w.kind, w.objs, e.kind, e.objs) {
			q.raise(e)
		}
	}
}

func (q *Queue) liftOn(w *Ticket, o Object) {
	var rs []*Ticket
	if o.onFile() {
		if s := q.files[o.ino]; s != nil {
			rs = s.ts
		}
	} else {
		rs = q.others
	}
	for _, r := range rs {
		if !r.outer && !r.lifted && q.against(w, r) {
			q.raise(r)
		}
	}
}

func (q *Queue) raise(t *Ticket) {
	if !t.lifted && !t.outer {
		t.lifted = true
		q.lifted = append(q.lifted, t)
	}
}

func (q *Queue) run(t *Ticket) {
	t.state = running
	if r := resourceOf(t.kind); r != noResource {
		q.used[r]++
	}
	if t.kind < kinds {
		q.busy++
	}
	beyond := false
	for _, o := range t.objs {
		if !o.onFile() {
			beyond = true
			continue
		}
		s := q.files[o.ino]
		if s == nil {
			s, _ = q.slots.Get().(*slot)
			q.files[o.ino] = s
		}
		if !slices.Contains(s.ts, t) {
			s.ts = append(s.ts, t)
		}
	}
	if beyond {
		q.others = append(q.others, t)
	}
}

func (q *Queue) unrun(t *Ticket) {
	t.state = waiting
	if r := resourceOf(t.kind); r != noResource {
		q.used[r]--
	}
	if t.kind < kinds {
		q.busy--
	}
	for _, o := range t.objs {
		if !o.onFile() {
			continue
		}
		s := q.files[o.ino]
		if s == nil {
			continue
		}
		if i := slices.Index(s.ts, t); i >= 0 {
			s.ts = slices.Delete(s.ts, i, i+1)
		}
		if len(s.ts) == 0 {
			delete(q.files, o.ino)
			q.slots.Put(s)
		}
	}
	if i := slices.Index(q.others, t); i >= 0 {
		q.others = slices.Delete(q.others, i, i+1)
	}
}
