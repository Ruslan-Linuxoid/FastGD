package quota

import (
	"log/slog"
	"strings"
	"testing"
)

func TestKeptStateThatCannotBeReadFails(t *testing.T) {
	t.Parallel()
	_, store, c := stand(t)
	q := New(store, c, Limits{}, slog.New(slog.DiscardHandler))
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := q.LoadRefusal(); err == nil || !strings.Contains(err.Error(), "the need to sign in") {
		t.Errorf("a need to sign in that cannot be read loads with %v", err)
	}
	if q.noLogin.Load() || q.refused.Load() != nil {
		t.Error("state that cannot be read brought something back")
	}
}

func TestAKeptRefusalOrQuotaThatCannotBeReadFails(t *testing.T) {
	t.Parallel()
	_, store, c := stand(t)
	q := New(store, c, Limits{}, slog.New(slog.DiscardHandler))
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := q.LoadDownloadRefusal(); err == nil {
		t.Error("a refusal of a download that cannot be read is taken for none")
	}
	if _, _, err := q.Load(); err == nil {
		t.Error("a quota that cannot be read is taken for none")
	}
	if q.dl.quota.Load() != nil || q.dl.abusive.Load() != nil || q.last.Load() != nil {
		t.Error("state that cannot be read brought something back")
	}
}
