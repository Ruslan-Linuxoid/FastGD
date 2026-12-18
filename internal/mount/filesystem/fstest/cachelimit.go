//go:build testhooks

package fstest

type DiskFunc func() (int64, error)

func (f DiskFunc) Free() (int64, error) { return f() }
