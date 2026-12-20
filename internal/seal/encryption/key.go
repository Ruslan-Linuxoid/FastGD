package encryption

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"filippo.io/age"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

type Key struct {
	id *age.X25519Identity
}

var ErrNoKey = errors.New("the file of the key of sealed files is not there")

func Generate(path string) error {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return err
	}
	text := fmt.Sprintf("# the key of the files FastGD seals in Drive: they cannot be read without it\n"+
		"# public key: %s\n%s\n", id.Recipient(), id)
	return durable.CreateFile(path, []byte(text))
}

func Load(path string) (*Key, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNoKey, path)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := ownKey(f); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, err := parse(line)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return k, nil
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return nil, fmt.Errorf("%s holds no key", path)
}

func parse(text string) (*Key, error) {
	id, err := age.ParseX25519Identity(strings.TrimSpace(text))
	if err != nil {
		return nil, err
	}
	return &Key{id: id}, nil
}

type Sealed struct {
	Size int64
	MD5  string
}

func (k *Key) Seal(dst io.Writer, src io.Reader) (Sealed, error) {
	sum := md5.New()
	counted := &counter{w: io.MultiWriter(dst, sum)}
	w, err := age.Encrypt(counted, k.id.Recipient())
	if err != nil {
		return Sealed{}, err
	}
	if _, err := io.Copy(w, src); err != nil {
		return Sealed{}, err
	}
	if err := w.Close(); err != nil {
		return Sealed{}, err
	}
	return Sealed{Size: counted.n, MD5: hex.EncodeToString(sum.Sum(nil))}, nil
}

func (k *Key) Open(src io.ReaderAt, size int64) (io.ReaderAt, int64, error) {
	r, n, err := age.DecryptReaderAt(src, size, k.id)
	if err != nil {
		return nil, 0, err
	}
	return r, n, nil
}

type counter struct {
	w io.Writer
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func ownKey(f *os.File) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() || fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s is not of uid %d alone: other users may read the key, "+
			"so it is not taken; chown it and chmod 600", f.Name(), os.Geteuid())
	}
	return nil
}
