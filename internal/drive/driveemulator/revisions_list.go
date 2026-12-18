package driveemulator

import (
	"net/http"

	"google.golang.org/api/drive/v3"
)

func (e *api) handleRevisionList(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	id := r.PathValue("id")
	if q := r.URL.Query(); q.Has("pageToken") && q.Get("pageToken") == "" {

		e.mu.Unlock()
		writeError(w, http.StatusForbidden, "pageTokenExpired", "The specified page token has expired.")
		return
	}
	if e.files[id] == nil {
		e.mu.Unlock()
		writeError(w, http.StatusNotFound, "notFound", "File not found: "+id+".")
		return
	}
	list := &drive.RevisionList{Kind: "drive#revisionList"}
	for _, rev := range e.revs[id] {
		list.Revisions = append(list.Revisions, apiRevision(rev))
	}
	e.mu.Unlock()
	writeJSON(w, list)
}

func (e *api) handleRevisionDelete(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	id := r.PathValue("id")
	var found, head bool
	there := e.files[id] != nil
	if there {
		e.revs[id], found, head = dropRevision(e.revs[id], r.PathValue("rev"))
	}
	e.mu.Unlock()
	switch {
	case !found:
		revisionNotFound(w, r, there)
	case head:
		writeError(w, http.StatusForbidden, "cannotDeleteHeadRevision", "The head revision cannot be deleted.")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
