package driveupload

import (
	"math"
	"strconv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	drive "google.golang.org/api/drive/v3"
)

type Client struct{ api *driveapi.Client }

func New(api *driveapi.Client) *Client { return &Client{api: api} }

type Option func(*drive.File)

func Sealed(s driveapi.Seal) Option {
	return func(f *drive.File) {
		f.AppProperties = map[string]string{
			drivekinds.SealKey:     drivekinds.SealAge,
			drivekinds.SealSizeKey: strconv.FormatInt(s.Size, 10),
		}
	}
}

func Unsealed() Option {
	return func(f *drive.File) {

		if f.AppProperties == nil {
			f.AppProperties = map[string]string{}
		}
		f.ForceSendFields = append(f.ForceSendFields, "AppProperties")
		f.NullFields = append(f.NullFields, "AppProperties."+drivekinds.SealKey, "AppProperties."+drivekinds.SealSizeKey)
	}
}

func withOptions(f *drive.File, opts []Option) *drive.File {
	for _, o := range opts {
		o(f)
	}
	return f
}

func atBound(t time.Time) bool {
	return t.Equal(time.Unix(0, math.MinInt64)) || t.Equal(time.Unix(0, math.MaxInt64))
}
