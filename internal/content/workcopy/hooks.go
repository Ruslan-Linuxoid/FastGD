//go:build testhooks

package workcopy

func (m *Copies) onDropping(dropping func()) { m.dropping = dropping }
