package drivechanges_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

func (s *stand) signIn() {
	s.t.Helper()
	clientID := filepath.Join(s.dir, "client_id.json")
	if err := os.WriteFile(clientID, []byte(`{"installed":{"client_id":"c","client_secret":"s",`+
		`"auth_uri":"http://emulator/auth","token_uri":"http://emulator`+driveemulator.TokenPath+`"}}`), 0o600); err != nil {
		s.t.Fatal(err)
	}
	token := filepath.Join(s.dir, "token.json")
	if err := signin.SaveToken(token, &oauth2.Token{AccessToken: "old", RefreshToken: "refresh",
		Expiry: time.Unix(1, 0)}); err != nil {
		s.t.Fatal(err)
	}
	if err := signin.SaveEmail(token, driveemulator.Email); err != nil {
		s.t.Fatal(err)
	}
	link := drivelink.New(drivelink.Options{Limits: testenv.Limits(), Base: fronted{s}})
	hc, err := signin.HTTPClient(context.Background(), clientID, token, link, slog.New(slog.DiscardHandler))
	if err != nil {
		s.t.Fatal(err)
	}
	if s.drive, err = driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator",
		Link: link, HTTPClient: hc}); err != nil {
		s.t.Fatal(err)
	}
}

func TestARefusedSignInFailsTheReadingAnew(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.WriteFile(s.emu.Root(), "old.txt", []byte("old"))
		s.start()
		s.clearRevisions()
		s.fields = "another set"
		s.signIn()
		s.emu.Limits.RefuseSignIn(true)
		s.open()
		if err := s.RereadTree(context.Background()); !driveerrors.IsLoginExpired(err) {
			t.Fatalf("the reading anew at a refused sign-in gives %v, want the sign-in expired", err)
		}
		if it := s.mustAt("old.txt"); it.Rev != "" {
			t.Fatalf("the tree is read anew at a refused sign-in: the item has the revision %q", it.Rev)
		}
	})
}
