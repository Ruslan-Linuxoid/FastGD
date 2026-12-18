//go:build realdrive

package driveapi_test

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"net/http"
	"testing"

	"golang.org/x/oauth2"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
)

func TestRealMissingItemAndBadToken(t *testing.T) {
	r := testenv.RealDrive(t)
	_, err := r.Drive.Get(t.Context(), "1fastgdTestNoSuchItem0000000000000")
	t.Logf("files.get of an item Drive does not hold: %v", err)
	if err == nil || driveerrors.IsRefusal(err) || !driveerrors.IsDenied(err) {
		t.Errorf("a missing item: a refusal %v, denied %v", driveerrors.IsRefusal(err), driveerrors.IsDenied(err))
	}
	_, err = r.Drive.UpdateMeta(t.Context(), "1fastgdTestNoSuchItem0000000000000", driveapi.MetaUpdate{Name: "x"})
	t.Logf("files.update of an item Drive does not hold: %v", err)
	if err == nil || driveerrors.IsRefusal(err) {
		t.Errorf("an update of a missing item is a refusal: %v", driveerrors.IsRefusal(err))
	}

	bad := &http.Client{Transport: &oauth2.Transport{
		Source: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "not-a-token"}),
		Base:   drivelink.New(drivelink.Options{}).Client().Transport,
	}}
	cl, err := driveapi.New(t.Context(), driveapi.Options{HTTPClient: bad})
	if err != nil {
		t.Fatal(err)
	}
	_, err = cl.RootID(t.Context())
	t.Logf("a call with a token Drive does not take: %v", err)
	if !driveerrors.IsLoginExpired(err) || driveerrors.IsRefusal(err) || driveerrors.IsNetwork(err) {
		t.Errorf("a bad token: an expired login %v, a refusal %v, the network %v",
			driveerrors.IsLoginExpired(err), driveerrors.IsRefusal(err), driveerrors.IsNetwork(err))
	}
}
