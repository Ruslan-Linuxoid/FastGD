package database

import "github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"

type Visible struct {
	*Store

	gone *[]stored.Gone
}

func (s *Store) Visible() Visible { return Visible{s, new([]stored.Gone)} }

func (s Visible) Pruned() []stored.Gone { return *s.gone }

func (s Visible) Went(g stored.Gone) { *s.gone = append(*s.gone, g) }
