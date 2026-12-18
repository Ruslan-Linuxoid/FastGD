package readout

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestStatusShowsStampsWithABadTime(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "meta.db")
	writeStampsWithABadTime(t, path)
	ro, err := database.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	st, err := ReadStatus(ro, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	requireStampsShownAsTheyWere(t, st)
}

func writeStampsWithABadTime(t *testing.T, path string) {
	t.Helper()
	s, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for key, v := range map[statekeys.Key]string{
		statekeys.Undone:          "soon Docs/a.txt: 400 bad",
		statekeys.DownloadRefused: "soon refused-id",
		statekeys.AbuseRefused:    "soon abusive-id",
		statekeys.Discarded:       "soon /copy: why",
	} {
		if err := s.SetState(key, v); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
}

func requireStampsShownAsTheyWere(t *testing.T, st Status) {
	t.Helper()
	if !st.Undone.IsZero() || st.UndoneWhat != "Docs/a.txt: 400 bad" {
		t.Fatalf("undone shows at %v as %q", st.Undone, st.UndoneWhat)
	}
	if !st.DownloadRefused.IsZero() || st.RefusedPath != "refused-id" {
		t.Fatalf("the refused download shows at %v as %q", st.DownloadRefused, st.RefusedPath)
	}
	if !st.AbuseRefused.IsZero() || st.AbusivePath != "abusive-id" {
		t.Fatalf("the refused abusive file shows at %v as %q", st.AbuseRefused, st.AbusivePath)
	}
	if !st.Discarded.IsZero() || st.DiscardedWhat != "" {
		t.Fatalf("the setting aside shows at %v as %q", st.Discarded, st.DiscardedWhat)
	}
}
