//go:build testhooks

package driveemulator_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestEmulatorGivesAFlaggedFileToItsOwnerAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		notMine, ack bool
		want         int
	}{
		"owner, no acknowledgement":   {false, false, http.StatusForbidden},
		"owner, acknowledgement":      {false, true, http.StatusOK},
		"not the owner, acknowledged": {true, true, http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, id, _ := fstest.Flagged(t, c.notMine)
			url := env.Srv.URL + "/drive/v3/files/" + id + "?alt=media"
			if c.ack {
				url += "&acknowledgeAbuse=true"
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body bytes.Buffer
			if _, err := body.ReadFrom(res.Body); err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != c.want {
				t.Fatalf("the download answered %d, want %d", res.StatusCode, c.want)
			}
			if c.want == http.StatusForbidden && !strings.Contains(body.String(), "cannotDownloadAbusiveFile") {
				t.Fatalf("the refusal is %s", body.String())
			}
		})
	}
}
