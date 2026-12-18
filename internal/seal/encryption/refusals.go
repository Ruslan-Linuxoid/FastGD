package encryption

import (
	"sync"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const (
	refusalEvery = 10 * time.Minute

	refusalsKept = 1024
)

type refusal struct{ folder, kind string }

type told struct {
	at      time.Time
	repeats int
}

type refusals struct {
	mu    sync.Mutex
	byKey map[refusal]*told
}

func (r *refusals) tell(key refusal, now time.Time) (bool, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byKey == nil {
		r.byKey = map[refusal]*told{}
	}
	if t, ok := r.byKey[key]; ok {
		if now.Sub(t.at) < refusalEvery {
			t.repeats++
			return false, 0
		}
		n := t.repeats
		t.at, t.repeats = now, 0
		return true, n
	}
	if len(r.byKey) >= refusalsKept {
		for k, t := range r.byKey {
			if now.Sub(t.at) >= refusalEvery {
				delete(r.byKey, k)
			}
		}
	}
	if len(r.byKey) < refusalsKept {
		r.byKey[key] = &told{at: now}
	}
	return true, 0
}

func (p *Policy) RefuseUnmarked(now time.Time, folder, what string) error {
	if folder == "" {
		return nil
	}
	tell, repeats := p.told.tell(refusal{folder, "seal"}, now)
	if !tell {
		return syscall.EACCES
	}
	p.log.Warn("a write is refused for the seal of a folder: the folder is marked to seal and the daemon has "+
		"no key of sealed files, or the file is sealed outside the folders marked to seal",
		"folder", folder, "to", what, "repeats", repeats)
	if err := p.store.SetState(statekeys.SealUnmarked, stamps.Of(now, folder)); err != nil {
		p.log.Warn("keep the refusal of a write for a seal", "err", err)
	}
	return syscall.EACCES
}

func (p *Policy) RefuseMove(now time.Time, src stored.Item, dst string) error {
	errno, inside := p.RefusedMove(src, dst)
	switch {
	case errno == 0:
		return nil
	case inside == "":
		return errno
	}
	if tell, _ := p.told.tell(refusal{inside, "seal-inside"}, now); tell {
		p.log.Warn("a folder is not moved across the border of a mark to seal with a folder marked to seal "+
			"inside it: move that one apart, or take its mark off", "folder", src.ID, "marked", inside)
		if err := p.store.SetState(statekeys.SealInside, stamps.Of(now, inside)); err != nil {
			p.log.Warn("keep the refusal of a move for a seal", "err", err)
		}
	}
	return errno
}
