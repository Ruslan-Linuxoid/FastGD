package encryption

import (
	"crypto/md5"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

const sealedDir = "sealed"

type Seals struct{ dir string }

func newSeals(cacheDir string) *Seals { return &Seals{dir: filepath.Join(cacheDir, sealedDir)} }

func (s *Seals) Seal(key *Key, id string, gen int64, body io.Reader) (string, error) {
	path := s.path(id, gen)
	if data, err := os.ReadFile(path + ".open"); err == nil {
		if _, err := os.Stat(path); err == nil {
			return strings.TrimSpace(string(data)), nil
		}
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", err
	}
	s.dropMade(id)
	sum := md5.New()
	err := durable.Write(path, true, func(w io.Writer) error {
		_, err := key.Seal(w, io.TeeReader(body, sum))
		return err
	})
	if err != nil {
		return "", err
	}
	openMD5 := hex.EncodeToString(sum.Sum(nil))
	return openMD5, durable.WriteFile(path+".open", []byte(openMD5+"\n"))
}

func (s *Seals) Open(id string, gen int64) (*os.File, int64, error) {
	fd, err := os.Open(s.path(id, gen))
	if err != nil {
		return nil, 0, err
	}
	fi, err := fd.Stat()
	if err != nil {
		fd.Close()
		return nil, 0, err
	}
	return fd, fi.Size(), nil
}

func (s *Seals) Kept(id string, gen int64) string {
	fd, err := os.Open(s.path(id, gen))
	if err != nil {
		return ""
	}
	defer fd.Close()
	sum := md5.New()
	if _, err := io.Copy(sum, fd); err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func (s *Seals) Sent(id string, gen int64) {
	s.Drop(id, gen)
	for _, t := range s.traces(id) {
		if t.Gen <= gen {
			_ = os.Remove(s.path(id, t.Gen) + ".sent")
		}
	}
}

func (s *Seals) Drop(id string, gen int64) {
	path := s.path(id, gen)
	_ = os.Remove(path)
	_ = os.Remove(path + ".open")
}

func (s *Seals) DropStale(store *database.Store) {
	names, err := filepath.Glob(filepath.Join(s.dir, "*"))
	if err != nil {
		return
	}
	for _, name := range names {

		base := filepath.Base(name)
		cut := strings.LastIndexByte(base, '-')
		if cut <= 0 {
			_ = os.Remove(name)
			continue
		}
		if it, err := store.ByID(base[:cut]); err != nil || !it.ContentLocal() {
			_ = os.Remove(name)
		}
	}
}

func (s *Seals) dropMade(id string) {
	names, _ := filepath.Glob(filepath.Join(s.dir, id) + "-*")
	for _, name := range names {
		gen, suffix, _ := strings.Cut(strings.TrimPrefix(filepath.Base(name), id+"-"), ".")
		if _, err := strconv.ParseInt(gen, 10, 64); err == nil && suffix != "sent" {
			_ = os.Remove(name)
		}
	}
}

func (s *Seals) path(id string, gen int64) string {
	return filepath.Join(s.dir, id+"-"+strconv.FormatInt(gen, 10))
}
