//go:build testhooks

package editstate

import "github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"

func (m *Keeper) Unlist(ino stored.Ino) {
	m.smu.Lock()
	defer m.smu.Unlock()
	delete(m.states, ino)
}

func (m *Keeper) OnFound(found func(*State)) { m.found.Store(&found) }
