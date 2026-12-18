package drivechanges_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func (s *stand) refuseEmail() {
	s.t.Helper()
	s.close()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "meta.db"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(context.Background(), `DELETE FROM state WHERE key = 'account_email'`); err != nil {
		s.t.Fatal(err)
	}
	for _, on := range []string{"INSERT", "UPDATE"} {
		if _, err := db.ExecContext(context.Background(), `CREATE TRIGGER refuse_email_`+on+` BEFORE `+on+
			` ON state WHEN NEW.key = 'account_email' BEGIN SELECT RAISE(ABORT, 'the disk is full'); END`); err != nil {
			s.t.Fatal(err)
		}
	}
}

func TestAQuotaReadWhoseEmailIsNotWrittenIsKept(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.refuseEmail()
		s.open()
		s.emu.SetQuota(1<<30, 1<<20)
		if err := s.RefreshQuota(t.Context()); err == nil {
			t.Fatal("scenario not built: the write of the email went through")
		}
		if total, free := s.limits.StatFs(); total != 1<<30 || free != 1<<30-1<<20 {
			t.Fatalf("df shows %d of %d free, want the quota just read", free, total)
		}
	})
}
