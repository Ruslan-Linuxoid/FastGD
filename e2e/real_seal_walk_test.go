//go:build e2e && realdrive

package e2e

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestRealMarkOfAWalkGoesBesideTheMarkToSeal(t *testing.T) {
	r := testenv.RealDrive(t)
	vault := r.MakeFolder("Vault", r.Folder)
	props := func() map[string]string {
		var f struct {
			AppProperties map[string]string `json:"appProperties"`
		}
		if code, body := r.GetJSON("files/"+vault, url.Values{"fields": {"appProperties"}}, &f); code != http.StatusOK {
			t.Fatalf("read the folder: %d %s", code, body)
		}
		return f.AppProperties
	}
	patch := func(p map[string]any) {
		if code, body := r.Call(http.MethodPatch, "files/"+vault, nil, map[string]any{"appProperties": p},
			nil); code != http.StatusOK {
			t.Fatalf("update the folder with %v: %d %s", p, code, body)
		}
	}
	patch(map[string]any{"fastgdSealFolder": "1"})
	patch(map[string]any{"fastgdSealWalk": "machine 1700000000"})
	if got := props(); got["fastgdSealFolder"] != "1" || got["fastgdSealWalk"] != "machine 1700000000" {
		t.Fatalf("after the mark of a walk the folder has %v", got)
	}
	patch(map[string]any{"fastgdSealWalk": nil})
	if got := props(); got["fastgdSealFolder"] != "1" || got["fastgdSealWalk"] != "" {
		t.Fatalf("after the mark of a walk went off the folder has %v", got)
	}
}
