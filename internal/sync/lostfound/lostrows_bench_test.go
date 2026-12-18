package lostfound_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func BenchmarkLeaveLost(b *testing.B) {
	for _, n := range []int{1_000, 10_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			s := store(b)
			inos := files(b, s, n)
			b.ReportAllocs()
			for b.Loop() {
				if err := filetree.Change(s.Visible(), "leave", func(o filetree.Ops) error { return leave(o, inos) }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func leave(o filetree.Ops, inos []stored.Ino) error {
	if err := lostfound.ForgetNotes(o, inos...); err != nil {
		return err
	}
	return o.Tx().Unshelve(inos...)
}

func files(b *testing.B, s *database.Store, n int) []stored.Ino {
	b.Helper()
	items := make([]stored.Item, n)
	for i := range items {
		items[i] = stored.Item{ID: fmt.Sprintf("1f%d", i), Kind: drivekinds.KindFile,
			Name: fmt.Sprintf("f%d.bin", i), Parent: "root", Size: 1, MD5: "m", Rev: "r1", Version: 1}
	}
	if err := s.PutItems(items); err != nil {
		b.Fatal(err)
	}
	inos := make([]stored.Ino, n)
	for i, it := range items {
		got, err := s.ByID(it.ID)
		if err != nil {
			b.Fatal(err)
		}
		inos[i] = got.Ino
	}
	return inos
}
