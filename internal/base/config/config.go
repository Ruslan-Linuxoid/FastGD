package config

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

const MinCacheSize = 1 << 30

const (
	DefaultTransferTime  = 10 * time.Second
	DefaultPrefetchShare = 1.0 / 8
)

type Config struct {
	File string

	MountIn      string
	MountPoint   string
	CacheDir     string
	CacheSize    int64
	ClientIDFile string
	TokenFile    string
	UID          uint32
	GID          uint32

	TransferTime time.Duration

	PrefetchShare float64

	MaxDownloadSpeed int64
	MaxUploadSpeed   int64

	FileMode, DirMode uint32

	SealKey string

	Places string

	PlacesMoved string

	Write bool
}

type Error struct {
	Key    string
	Reason string
}

func (e *Error) Error() string { return fmt.Sprintf("in the config, %s: %s", e.Key, e.Reason) }

type file struct {
	MountIn      string `toml:"mount_in"`
	CacheDir     string `toml:"cache_dir"`
	CacheSize    string `toml:"cache_size"`
	ClientIDFile string `toml:"client_id_file"`
	TokenFile    string `toml:"token_file"`
	UID          int64  `toml:"uid"`
	GID          int64  `toml:"gid"`

	TransferTime     string  `toml:"transfer_time"`
	PrefetchShare    float64 `toml:"prefetch_share"`
	MaxDownloadSpeed string  `toml:"max_download_speed"`
	MaxUploadSpeed   string  `toml:"max_upload_speed"`
	FileMode         string  `toml:"file_mode"`
	DirMode          string  `toml:"dir_mode"`
	SealKey          string  `toml:"seal_key"`
	Places           string  `toml:"places"`
	PlacesMoved      string  `toml:"places_moved"`
	Write            bool    `toml:"write"`
}

const (
	DefaultFileMode = 0o600
	DefaultDirMode  = 0o700
)

func Load(path string) (*Config, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("the config %s: %w", path, err)
	}
	path = abs

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := Parse(string(data))
	if err == nil {
		c.File = path
	}
	if err == nil && c.SealKey == "" {
		c.SealKey = filepath.Join(filepath.Dir(path), DefaultSealKey)
	}
	if err == nil && c.PlacesMoved == "" {
		c.PlacesMoved = filepath.Join(filepath.Dir(path), DefaultPlacesMoved)
	}
	return c, err
}

const DefaultPlaces = "/var/lib/fastgd-helper/places.json"

const notAbsolute = "not an absolute path"

const DefaultPlacesMoved = "places.moved"

const DefaultSealKey = "seal.key"

func Parse(data string) (*Config, error) {
	var f file
	md, err := toml.Decode(data, &f)
	if err != nil {
		return nil, fmt.Errorf("in the config, %w", err)
	}
	if md.IsDefined("mount_point") {
		return nil, &Error{Key: "mount_point", Reason: "is replaced by mount_in, the folder the daemon keeps its " +
			"mount folder in, " + MountPrefix + "<the email of the account>"}
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return nil, &Error{Key: keys[0].String(), Reason: "unknown key"}
	}
	if err := checkRequired(&md); err != nil {
		return nil, err
	}

	c := &Config{
		TransferTime: DefaultTransferTime, PrefetchShare: DefaultPrefetchShare,
		FileMode: DefaultFileMode, DirMode: DefaultDirMode,
	}
	for _, read := range []func(*toml.MetaData, *file, *Config) error{
		readTransferTime, readPrefetchShare, readSpeeds, readModes, readPaths, readCacheSize, readOwner, readFiles,
	} {
		if err := read(&md, &f, c); err != nil {
			return nil, err
		}
	}
	c.Write = f.Write
	return c, nil
}

func readFiles(_ *toml.MetaData, f *file, c *Config) error {
	if f.SealKey != "" && !filepath.IsAbs(f.SealKey) {
		return &Error{Key: "seal_key", Reason: notAbsolute}
	}
	c.SealKey = f.SealKey
	if f.Places != "" && !filepath.IsAbs(f.Places) {
		return &Error{Key: "places", Reason: notAbsolute}
	}
	c.Places = cmp.Or(f.Places, DefaultPlaces)
	if f.PlacesMoved != "" && !filepath.IsAbs(f.PlacesMoved) {
		return &Error{Key: "places_moved", Reason: notAbsolute}
	}
	c.PlacesMoved = f.PlacesMoved
	return nil
}

const MountPrefix = "FastGD - "

func MountName(email string) string {

	for _, d := range []string{"@gmail.com", "@googlemail.com"} {
		if n := len(email) - len(d); n >= 0 && strings.EqualFold(email[n:], d) {
			return email[:n]
		}
	}
	return email
}

func MountFolder(mountIn, email string) string {
	return filepath.Join(mountIn, MountPrefix+MountName(email))
}

func Inside(path, dir string) bool {
	return path == dir || dir == "/" || strings.HasPrefix(path, dir+"/")
}

const (
	kib = 1 << 10
	mib = 1 << 20
	gib = 1 << 30
	tib = 1 << 40
)

func unitMultiple(letter byte) int64 {
	switch letter {
	case 'K', 'k':
		return kib
	case 'M', 'm':
		return mib
	case 'G', 'g':
		return gib
	case 'T', 't':
		return tib
	}
	return 1
}

func ParseSize(s string) (int64, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimSuffix(strings.TrimSuffix(t, "B"), "i")
	if t == "" {
		return 0, fmt.Errorf("%q is not a size", s)
	}
	mult := unitMultiple(t[len(t)-1])
	if mult > 1 {
		t = t[:len(t)-1]
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
	if err != nil || !(n > 0) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("%q is not a size, expected something like 50G", s)
	}
	v := n * float64(mult)
	if v < 1 {
		return 0, fmt.Errorf("%q is less than a byte", s)
	}

	if v >= math.MaxInt64 {
		return 0, fmt.Errorf("%q is too large", s)
	}
	return int64(v), nil
}
