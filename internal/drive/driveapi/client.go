package driveapi

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

const MimeFolder = "application/vnd.google-apps.folder"

const listPageSize = 1000

const fileFields = "id,name,mimeType,parents,driveId,sharedWithMeTime,trashed,explicitlyTrashed,size,md5Checksum," +
	"headRevisionId,version,modifiedTime,createdTime,shortcutDetails(targetId),appProperties,ownedByMe," +
	"capabilities(" + rightsAsked + ")"

const rightsAsked = "canModifyContent,canTrash,canRename,canAddChildren,canRemoveChildren,canDownload," +
	"canRemoveMyDriveParent,canAddMyDriveParent,canReadRevisions,canMoveItemWithinDrive,canMoveItemOutOfDrive"

const fieldsRead = "sealFolder"

func FieldsMark() string {
	sum := sha256.Sum256([]byte(fileFields + "|" + fieldsRead))
	return hex.EncodeToString(sum[:8])
}

type File struct {
	ID       string
	Name     string
	MimeType string
	Parents  []string

	DriveID string

	Shared  bool
	Trashed bool

	OwnTrashed bool
	Size       int64
	MD5        string

	HeadRevision string
	Version      int64
	Modified     time.Time
	Created      time.Time

	ShortcutTarget string

	ViewLink string

	Can Rights

	Seal *Seal

	SealedFolder bool

	NotMine bool
}

type Rights struct {
	ModifyContent, Trash, Rename, Move, AddChildren, RemoveChildren, Download, OutOfDrive bool
}

type Options struct {
	BaseURL string

	Link *drivelink.Link

	HTTPClient *http.Client

	Limits drivelink.Limits

	Speed Speed

	Log *slog.Logger

	ReadOnly bool
}

type Client struct {
	revisions

	t *transport
}

type transport struct {
	svc  *drive.Service
	link *drivelink.Link

	http       *http.Client
	uploadBase string

	units atomic.Int64
	bytes atomic.Int64

	speed    Speed
	down, up *rate.Limiter

	changesPage *pageSize

	readOnly bool
}

func (c *Client) Reconnects() <-chan struct{} { return c.t.link.Reconnects() }

func (c *Client) Offline() bool { return c.t.link.Offline() }

func (c *Client) Speed() Speed { return c.t.speed }

const googleBase = "https://www.googleapis.com"

func New(ctx context.Context, o Options) (*Client, error) {
	if o.Link == nil {
		o.Link = drivelink.New(drivelink.Options{Limits: o.Limits})
	}
	if o.HTTPClient == nil {
		o.HTTPClient = o.Link.Client()
	}

	hc := *o.HTTPClient
	if hc.Transport == nil {
		hc.Transport = http.DefaultTransport
	}
	hc.Transport = o.Link.Watch(rightsGiven{hc.Transport})
	o.HTTPClient = &hc
	opts := []option.ClientOption{option.WithHTTPClient(o.HTTPClient)}
	base := googleBase
	if o.BaseURL != "" {
		base = strings.TrimSuffix(o.BaseURL, "/")
		opts = append(opts, option.WithEndpoint(base+"/drive/v3/"))
	}
	svc, err := drive.NewService(ctx, opts...)
	if err != nil {
		return nil, err
	}
	t := &transport{
		svc: svc, link: o.Link, http: o.HTTPClient, uploadBase: base,
		speed: o.Speed, down: newThrottle(o.Speed.Download), up: newThrottle(o.Speed.Upload),
		changesPage: newPageSize(cmp.Or(o.Log, slog.New(slog.DiscardHandler))), readOnly: o.ReadOnly,
	}
	hc.CheckRedirect = t.redirectsToDrive(hc.CheckRedirect)
	return &Client{t: t, revisions: revisions{t: t}}, nil
}

func (c *Client) RootID(ctx context.Context) (string, error) {
	f, err := get(ctx, c.t, costOther, func() (*drive.File, error) {
		return c.t.svc.Files.Get("root").Fields("id").Context(ctx).Do()
	})
	if err != nil {
		return "", fmt.Errorf("root: %w", err)
	}
	return f.Id, nil
}

func (c *Client) Get(ctx context.Context, id string) (*File, error) {
	f, err := get(ctx, c.t, costOther, func() (*drive.File, error) {
		return c.t.svc.Files.Get(id).Fields(fileFields + ",webViewLink").SupportsAllDrives(true).Context(ctx).Do()
	})
	if driveerrors.HasCode(err, http.StatusNotFound) {
		return nil, fmt.Errorf("get %s: %w", id, driveerrors.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("get %s: %w", id, err)
	}
	out, err := convert(f)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) StartPageToken(ctx context.Context) (string, error) {
	t, err := get(ctx, c.t, costOther, func() (*drive.StartPageToken, error) {
		return c.t.svc.Changes.GetStartPageToken().SupportsAllDrives(true).Context(ctx).Do()
	})
	if err != nil {
		return "", fmt.Errorf("start page token: %w", err)
	}
	return t.StartPageToken, nil
}

func (c *Client) ListAll(ctx context.Context, fn func([]File) error) error {
	token := ""
	for {
		call := c.t.svc.Files.List().
			Q("trashed = false").
			Corpora("allDrives").
			IncludeItemsFromAllDrives(true).
			SupportsAllDrives(true).
			PageSize(listPageSize).
			Fields("nextPageToken,files(" + fileFields + ")").
			Context(ctx)
		if token != "" {
			call = call.PageToken(token)
		}
		page, err := get(ctx, c.t, costList, func() (*drive.FileList, error) {
			return call.Do()
		})
		if err != nil {
			return fmt.Errorf("list: %w", err)
		}
		files := make([]File, 0, len(page.Files))
		for _, f := range page.Files {
			cf, err := convert(f)
			if err != nil {
				return err
			}
			files = append(files, cf)
		}
		if err := fn(files); err != nil {
			return err
		}
		if page.NextPageToken == "" {
			return nil
		}
		token = page.NextPageToken
	}
}
