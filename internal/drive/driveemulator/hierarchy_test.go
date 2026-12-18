package driveemulator

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDriveRefusesWhatGoesOverItsHierarchy(t *testing.T) {
	t.Parallel()
	e := New()
	e.Limits.SetHierarchyLimits(1, 2)
	a := e.Mkdir(e.Root(), "a")
	b := e.Mkdir(a, "b")
	loose := e.Mkdir(e.Root(), "loose")
	for _, c := range []struct {
		name, method, target, body, reason string
	}{
		{"a second item in a", http.MethodPost, "/drive/v3/files",
			`{"name":"x","parents":["` + a + `"]}`, "numChildrenInNonRootLimitExceeded"},
		{"a folder at the third level", http.MethodPost, "/drive/v3/files",
			`{"name":"c","mimeType":"` + MimeFolder + `","parents":["` + b + `"]}`, "myDriveHierarchyDepthLimitExceeded"},
		{"a folder moved to the third level", http.MethodPatch,
			"/drive/v3/files/" + loose + "?addParents=" + b + "&removeParents=" + e.Root(), `{}`,
			"myDriveHierarchyDepthLimitExceeded"},
	} {
		req := httptest.NewRequestWithContext(t.Context(), c.method, c.target, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), c.reason) {
			t.Errorf("%s gets %d %s, want 403 %s", c.name, rec.Code, rec.Body.String(), c.reason)
		}
	}
}
