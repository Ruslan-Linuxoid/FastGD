package driveemulator

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fetch(t *testing.T, srv *httptest.Server, id, app string) ([]byte, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/drive/v3/files/"+id+"?alt=media", nil)
	if err != nil {
		t.Fatal(err)
	}
	if app != "" {
		req.Header.Set(appHeader, app)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func TestACutPastTheBodyIsKeptForTheNextDownload(t *testing.T) {
	t.Parallel()
	e := New()
	srv := httptest.NewServer(e)
	defer srv.Close()
	small := e.WriteFile(e.Root(), "small.bin", bytes.Repeat([]byte("s"), 10))
	big := e.WriteFile(e.Root(), "big.bin", bytes.Repeat([]byte("b"), 100))
	e.Media.CutMedia(1, 50)
	if got, err := fetch(t, srv, small, ""); err != nil || len(got) != 10 {
		t.Fatalf("the small file came as %d bytes: %v", len(got), err)
	}
	if got, err := fetch(t, srv, big, ""); err == nil || len(got) != 50 {
		t.Fatalf("the big file came as %d bytes with %v, want 50 and a cut", len(got), err)
	}
}

func TestADownloadOfAnotherAppIsCutAsAnyOther(t *testing.T) {
	t.Parallel()
	e := New()
	srv := httptest.NewServer(e)
	defer srv.Close()
	id := e.WriteFile(e.Root(), "f.bin", bytes.Repeat([]byte("f"), 100))
	e.Media.CutMedia(1, 5)
	if got, err := fetch(t, srv, id, "other"); err == nil || len(got) != 5 {
		t.Fatalf("the other app got %d bytes with %v, want 5 and a cut", len(got), err)
	}
}

func deleteRevision(t *testing.T, srv *httptest.Server, id, rev string) int {
	t.Helper()
	url := srv.URL + "/drive/v3/files/" + id + "/revisions/" + rev
	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestTheAPIDeletesAnOldRevisionOnceAndKeepsTheHead(t *testing.T) {
	t.Parallel()
	e := New()
	srv := httptest.NewServer(e)
	defer srv.Close()
	id := e.WriteFile(e.Root(), "f.bin", []byte("one"))
	e.Update(id, func(f *File) { f.Content = []byte("two") })
	revs := e.Revisions(id)
	if len(revs) != 2 {
		t.Fatalf("the file has %d revisions, want 2", len(revs))
	}
	got := []int{deleteRevision(t, srv, id, revs[1].ID), deleteRevision(t, srv, id, revs[0].ID),
		deleteRevision(t, srv, id, revs[0].ID)}
	want := []int{http.StatusForbidden, http.StatusNoContent, http.StatusNotFound}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("the deletes of the head, the old one and it again answered %v, want %v", got, want)
	}
	if left := e.Revisions(id); len(left) != 1 || left[0].ID != revs[1].ID {
		t.Fatalf("after the deletes the file has %v, want the head %s alone", left, revs[1].ID)
	}
}
