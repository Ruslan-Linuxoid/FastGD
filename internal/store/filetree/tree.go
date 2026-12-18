package filetree

import "github.com/Ruslan-Linuxoid/FastGD/internal/store/database"

type Tree struct {
	s *database.Store
}

func New(s *database.Store) Tree { return Tree{s} }
