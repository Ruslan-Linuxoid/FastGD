package driveemulator

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAnUpdateMovesAnItemOntoTheDriveOfItsParent(t *testing.T) {
	t.Parallel()
	e := New()
	team := e.AddSharedDrive("Team")
	id := e.WriteFile(e.Root(), "a.txt", []byte("a"))
	e.Update(id, func(f *File) { f.Parents = []string{team} })
	if f, _ := e.Get(id); f.DriveID != team {
		t.Fatalf("the item moved into the shared drive lies on the drive %q, want %q", f.DriveID, team)
	}
}

func TestAPartOfASecondToWaitIsAWholeOne(t *testing.T) {
	t.Parallel()
	e := New()
	e.Limits.FailRequests(1, http.StatusTooManyRequests, "rateLimitExceeded", 500*time.Millisecond)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/drive/v3/about", nil))
	if got := rec.Header().Get("Retry-After"); rec.Code != http.StatusTooManyRequests || got != "1" {
		t.Fatalf("the refusal is %d with Retry-After %q, want 429 with 1", rec.Code, got)
	}
}
