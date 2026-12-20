package signin

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"golang.org/x/oauth2"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
)

type SignedIn struct {
	Email, EmailFile string
	EmailErr         error
}

func SignIn(ctx context.Context, clientID, token, listen string, prompts io.Writer, open func(string),
) (SignedIn, error) {
	cfg, err := Client(clientID)
	if err != nil {
		return SignedIn{}, err
	}
	link := drivelink.New(drivelink.Options{})
	hc := link.Client()
	t, err := Login(ctx, cfg, listen, prompts, open, hc)
	if err != nil {
		return SignedIn{}, err
	}
	in := SignedIn{EmailFile: EmailFile(token)}
	in.Email, in.EmailErr = accountEmail(ctx, link, cfg.Client(context.WithValue(ctx, oauth2.HTTPClient, hc), t))
	if err := keepEmail(token, in); err != nil {
		return SignedIn{}, err
	}
	return in, SaveToken(token, t)
}

func keepEmail(token string, in SignedIn) error {
	if in.EmailErr == nil {
		return SaveEmail(token, in.Email)
	}
	if err := os.Remove(EmailFile(token)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return diskio.SyncDir(filepath.Dir(token), diskio.Background)
}

func accountEmail(ctx context.Context, link *drivelink.Link, hc *http.Client) (string, error) {
	cl, err := driveapi.New(ctx, driveapi.Options{Link: link, HTTPClient: hc})
	if err != nil {
		return "", err
	}
	return AskEmail(cl)(ctx)
}

var errNoEmail = errors.New("no email of the account in the answer of Drive")

func AskEmail(cl *driveapi.Client) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		a, err := cl.Account(ctx)
		if err == nil && a.Email == "" {
			err = errNoEmail
		}
		return a.Email, err
	}
}
