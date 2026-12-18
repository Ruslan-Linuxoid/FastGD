package driveupload_test

import (
	"errors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestASessionAddressNotOfDriveIsCalledNever(t *testing.T) {
	t.Parallel()
	var called atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called.Add(1) }))
	defer other.Close()
	drv := httptest.NewServer(http.NotFoundHandler())
	defer drv.Close()
	c, err := driveapi.New(t.Context(), driveapi.Options{BaseURL: drv.URL, HTTPClient: &http.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	session := other.URL + "/upload/drive/v3/files?upload_id=1"
	_, err = driveupload.New(c).SendChunk(t.Context(), session, 0, 4, 4, strings.NewReader("data"))
	if !errors.Is(err, driveerrors.ErrSessionGone) {
		t.Errorf("a chunk to a session not of Drive ends with %v, want ErrSessionGone", err)
	}
	if _, err := driveupload.New(c).UploadStatus(t.Context(), session, 4); !errors.Is(err, driveerrors.ErrSessionGone) {
		t.Errorf("the status of a session not of Drive ends with %v, want ErrSessionGone", err)
	}
	if n := called.Load(); n != 0 {
		t.Fatalf("the address not of Drive got %d requests", n)
	}
}

func TestARedirectOutOfDriveIsNotFollowed(t *testing.T) {
	t.Parallel()
	var called atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called.Add(1) }))
	defer other.Close()
	drv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusTemporaryRedirect)
	}))
	defer drv.Close()
	c, err := driveapi.New(t.Context(), driveapi.Options{BaseURL: drv.URL, HTTPClient: &http.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = driveupload.New(c).UploadStatus(t.Context(), drv.URL+"/upload/drive/v3/files?upload_id=1", 4)
	if err == nil || driveerrors.IsNetwork(err) {
		t.Errorf("the status of a session redirected out of Drive ends with %v, the network %v", err,
			driveerrors.IsNetwork(err))
	}
	if n := called.Load(); n != 0 {
		t.Fatalf("the address not of Drive got %d requests", n)
	}
}

func TestASessionOpenedAtAnAddressNotOfDriveFails(t *testing.T) {
	t.Parallel()
	drv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://upload.example.com/upload/drive/v3/files?upload_id=1")
		w.WriteHeader(http.StatusOK)
	}))
	defer drv.Close()
	c, err := driveapi.New(t.Context(), driveapi.Options{BaseURL: drv.URL, HTTPClient: &http.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := driveupload.New(c).StartCreate(t.Context(), "id1", "a.txt", "parent", "text/plain", time.Now(), 4)
	if err == nil {
		t.Fatalf("a session opened at %q", session)
	}
}

func TestSessionAddressStaysOutOfErrors(t *testing.T) {
	t.Parallel()
	emu := driveemulator.New()
	srv := httptest.NewServer(emu)
	defer srv.Close()
	limits := drivelink.DefaultLimits()
	limits.RetryFor, limits.IdleRead, limits.PerSecond = 300*time.Millisecond, time.Second, 1e6
	cl, err := driveapi.New(t.Context(), driveapi.Options{BaseURL: srv.URL, HTTPClient: &http.Client{}, Limits: limits})
	if err != nil {
		t.Fatal(err)
	}
	emu.SetOffline(true)
	session := srv.URL + "/upload/drive/v3/files?uploadType=resumable&upload_id=SECRET123"
	_, err = driveupload.New(cl).UploadStatus(t.Context(), session, 10)
	if err == nil || strings.Contains(err.Error(), "SECRET123") || strings.Contains(err.Error(), "upload_id") {
		t.Fatalf("the status question of a session that cannot be reached ended with %v", err)
	}
	if !driveerrors.IsNetwork(err) {
		t.Fatalf("the error is not one of the network: %v", err)
	}
	_, err = driveupload.New(cl).SendChunk(t.Context(), session, 0, 4, 10, strings.NewReader("data"))
	if err == nil || strings.Contains(err.Error(), "SECRET123") {
		t.Fatalf("the chunk of a session that cannot be reached ended with %v", err)
	}
}
