//go:build testhooks

package cacheroom

func (c *Room) OnRefreshWaits(waits func()) { c.room.waits.Store(&waits) }
