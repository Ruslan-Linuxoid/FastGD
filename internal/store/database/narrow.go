package database

import (
	"encoding/json"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type content Store

func (s *Store) Content() *content { return (*content)(s) }

type local Store

func (s *Store) Local() *local { return (*local)(s) }

type upgrade Store

func UpgradeOf(s *Store) *upgrade { return (*upgrade)(s) }

func (s *content) ByID(id string) (stored.Item, error)     { return (*Store)(s).ByID(id) }
func (s *content) Knows(id string) (bool, error)           { return (*Store)(s).Knows(id) }
func (s *local) ByIno(ino stored.Ino) (stored.Item, error) { return (*Store)(s).ByIno(ino) }
func (s *local) ByID(id string) (stored.Item, error)       { return (*Store)(s).ByID(id) }
func (s *local) Dirty() ([]stored.Item, error)             { return (*content)(s).Dirty() }

func (s *local) InTx(what string, change func(tx Tx) error) error {
	return (*Store)(s).InTx(what, change)
}

func (s *local) StayingHere(inos []stored.Ino) (map[stored.Ino]bool, error) {
	set, err := json.Marshal(inos)
	if err != nil {
		return nil, err
	}
	rows, err := s.r.Query(`SELECT ino, trashed OR lost OR service FROM items `+
		`WHERE ino IN (SELECT value FROM json_each(?))`, string(set))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[stored.Ino]bool, len(inos))
	for rows.Next() {
		var ino stored.Ino
		var here bool
		if err := rows.Scan(&ino, &here); err != nil {
			return nil, err
		}
		out[ino] = here
	}
	return out, rows.Err()
}
