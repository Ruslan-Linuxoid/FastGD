package driveemulator

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	drive "google.golang.org/api/drive/v3"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/refusals"
)

type revision struct {
	id      string
	content []byte
	md5     string

	keep bool
}

type Revision struct {
	ID   string
	Keep bool

	MD5 string
}

func (e *items) revise(f *File) {
	if f.MimeType == MimeFolder || f.MimeType == MimeShortcut || f.isGoogleType() {
		return
	}
	revs := e.revs[f.ID]
	if n := len(revs); n == 0 || revs[n-1].md5 != f.md5 {
		e.revCount++
		revs = append(revs, &revision{id: "rev" + strconv.Itoa(e.revCount), content: f.Content, md5: f.md5})
		e.revs[f.ID] = revs
	}
	f.HeadRevision = revs[len(revs)-1].id
}

func (e *Emulator) Revisions(id string) []Revision {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Revision, 0, len(e.revs[id]))
	for _, r := range e.revs[id] {
		out = append(out, Revision{ID: r.id, Keep: r.keep, MD5: r.md5})
	}
	return out
}

func (e *items) DeleteRevision(id, rev string) {
	e.locked(func() {
		e.revs[id] = slices.DeleteFunc(slices.Clone(e.revs[id]), func(r *revision) bool { return r.id == rev })
	})
}

func dropRevision(revs []*revision, rev string) (left []*revision, found, head bool) {
	i := slices.IndexFunc(revs, func(r *revision) bool { return r.id == rev })
	if i < 0 || i == len(revs)-1 {
		return revs, i >= 0, i >= 0
	}
	return slices.Delete(slices.Clone(revs), i, i+1), true, false
}

func (e *items) revisionOf(id, rev string) *revision {
	for _, r := range e.revs[id] {
		if r.id == rev && e.files[id] != nil {
			return r
		}
	}
	return nil
}

func apiRevision(r *revision) *drive.Revision {
	return &drive.Revision{
		Kind: "drive#revision", Id: r.id, Md5Checksum: r.md5, Size: int64(len(r.content)), KeepForever: r.keep,
		ForceSendFields: []string{"KeepForever", "Size"},
	}
}

func (e *api) handleRevisionGet(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	rev := e.Items.revisionOf(r.PathValue("id"), r.PathValue("rev"))
	var meta *drive.Revision
	var content []byte

	var abusive, forbidden, noRevisions, there bool
	if f := e.files[r.PathValue("id")]; f != nil {
		abusive, forbidden = f.abuseRefused(flag(r.URL.Query(), "acknowledgeAbuse")), f.CannotDownload
		noRevisions, there = f.CannotReadRevisions, true
	}
	overQuota := e.Limits.OverQuota(r.PathValue("id"))
	if rev != nil {

		meta, content = apiRevision(rev), rev.content
	}
	e.mu.Unlock()
	switch {
	case rev == nil:
		revisionNotFound(w, r, there)
	case !refusals.IsMedia(r):
		writeJSON(w, meta)
	case noRevisions:

		writeError(w, http.StatusForbidden, "downloadRestrictedForRevision",
			"The user cannot download a blob file revision.")
	case forbidden:
		writeError(w, http.StatusForbidden, "cannotDownloadFile", "This file cannot be downloaded by the user.")
	case abusive:
		writeAbusive(w)
	case overQuota:
		refusals.WriteDownloadQuota(w)
	default:
		e.Media.serveMedia(w, r, content)
	}
}

func (e *api) handleRevisionPatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		KeepForever *bool `json:"keepForever"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "parseError", err.Error())
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	rev := e.Items.revisionOf(r.PathValue("id"), r.PathValue("rev"))
	if rev == nil {
		revisionNotFound(w, r, e.files[r.PathValue("id")] != nil)
		return
	}
	if body.KeepForever != nil {

		if f := e.files[r.PathValue("id")]; !*body.KeepForever && rev.keep && (f == nil || f.HeadRevision != rev.id) {
			writeError(w, http.StatusBadRequest, "illegalKeepForeverModification",
				"Bad Request. Cannot update a revision to false that is marked as keepForever.")
			return
		}
		rev.keep = *body.KeepForever
	}
	writeJSON(w, apiRevision(rev))
}

func (e *items) KeepRevision(id, rev string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r := e.revisionOf(id, rev); r != nil {
		r.keep = true
	}
}

func revisionNotFound(w http.ResponseWriter, r *http.Request, there bool) {
	if !there {
		notFound(w, r.PathValue("id"))
		return
	}
	writeError(w, http.StatusNotFound, "notFound", "Revision not found: "+r.PathValue("rev")+".")
}
