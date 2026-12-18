package database

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const sentSet = `r_name = :sent_name, r_parent = :sent_parent, r_trashed = :sent_trashed, r_mtime = :sent_mtime,
	meta_dirty = CASE WHEN name = :sent_name AND parent = :sent_parent AND trashed = :sent_trashed AND mtime = :sent_mtime
		THEN 0 ELSE meta_dirty END`

func sentArgs(m stored.Sent) []any {
	return []any{sql.Named("sent_name", m.Name), sql.Named("sent_parent", m.Parent),
		sql.Named("sent_trashed", m.Trashed), sql.Named("sent_mtime", stamps.Nanos(m.Mtime))}
}

func remoteArgs(r stored.Remote) []any {
	return []any{sql.Named("md5", r.MD5), sql.Named("rev", r.Rev), sql.Named("version", r.Version), sql.Named("mime",
		r.Mime)}
}

func (s *local) MarkCreated(ino stored.Ino, r stored.Remote, m stored.Sent) error {
	return inTx((*Store)(s), "mark created", func(tx txn) error {
		args := append(append(remoteArgs(r), sql.Named("ino", ino)), sentArgs(m)...)
		_, err := tx.Exec(`UPDATE items SET r_exists = 1, md5 = :md5, rev = :rev, r_md5 = :md5, r_version = :version, mime `+
			`= :mime, `+
			sentSet+` WHERE ino = :ino`, args...)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM upload_sessions WHERE ino = ?`, ino); err != nil {
			return err
		}
		return nil
	})
}

func (s *local) UploadSession(ino stored.Ino) (stored.Session, error) {
	var ses stored.Session
	var mtime int64
	err := s.r.QueryRow(`SELECT address, name, parent, mtime FROM upload_sessions WHERE ino = ?`, ino).
		Scan(&ses.Address, &ses.Name, &ses.Parent, &mtime)
	if errors.Is(err, sql.ErrNoRows) {
		return stored.Session{}, nil
	}
	if err != nil {
		return stored.Session{}, fmt.Errorf("upload session: %w", err)
	}
	ses.Mtime = stamps.FromNanos(mtime).UTC()
	return ses, nil
}
