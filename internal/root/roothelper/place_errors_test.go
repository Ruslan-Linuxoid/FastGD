package roothelper

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestOnlyWhatLiesAtThePlaceTakesIt(t *testing.T) {
	t.Parallel()
	for err, taken := range map[error]bool{
		unix.ENOENT: true, unix.ENOTDIR: true, unix.ELOOP: true,
		unix.EMFILE: false, unix.EIO: false, unix.ENOMEM: false,
	} {
		if got := errors.Is(placeErr(err), folderlist.ErrPlaceTaken); got != taken {
			t.Errorf("%v takes the place: %v, want %v", err, got, taken)
		}
	}
}

func TestTheFolderOfAnItemAtTheTopIsClosedWithItsDescriptor(t *testing.T) {
	fd, err := unix.Open(t.TempDir(), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFD(fd)
	r := copyRoot{fd: fd, name: "place"}
	before := openFDs(t)
	for range 50 {
		above, err := r.folderOf("a.txt")
		if err != nil {
			t.Fatal(err)
		}
		closeFD(above)
	}
	if after := openFDs(t); after != before {
		t.Fatalf("50 deletions at the top of a place leave %d descriptors open", after-before)
	}
}

func openFDs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

type conn struct {
	bytes.Buffer

	in     *bytes.Reader
	closed bool
}

func (c *conn) Read(p []byte) (int, error) { return c.in.Read(p) }

func (c *conn) Close() error {
	c.closed = true
	return nil
}

func TestABrokenRequestIsRefusedAndClosesTheConnection(t *testing.T) {
	t.Parallel()
	c := &conn{in: bytes.NewReader([]byte(`{"target": `))}
	if err := (&helper{}).serve(c); err == nil {
		t.Fatal("a broken request ends the serving with no error")
	}
	var rep reply
	if err := json.NewDecoder(&c.Buffer).Decode(&rep); err != nil || rep.Error == "" || !c.closed {
		t.Fatalf("a broken request is answered %+v, %v, the connection closed: %v", rep, err, c.closed)
	}
}
