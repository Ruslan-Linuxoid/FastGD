package database

import "github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"

type keepNone struct{}

func (keepNone) Keeps(stored.Change, *stored.Item) (bool, error) { return false, nil }
