package driveemulator

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAMissingFileIsAnsweredAsDriveAnswersIt(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(New())
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/drive/v3/files/nosuch", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound || got.Error.Message != "File not found: nosuch." ||
		len(got.Error.Errors) != 1 || got.Error.Errors[0].Reason != "notFound" {
		t.Fatalf("a missing file got %d %+v", resp.StatusCode, got)
	}
}
