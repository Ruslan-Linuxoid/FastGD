package fuseserver

import (
	"errors"
	"strings"
	"syscall"
	"testing"

	"github.com/hanwen/go-fuse/v2/fuse"
)

func TestAWriteReachesTheDaemonInTheLargestRequests(t *testing.T) {
	if got := mountOptions(nil).MaxWrite; got != fuse.MAX_KERNEL_WRITE {
		t.Fatalf("the mount takes writes of %d bytes, want %d", got, fuse.MAX_KERNEL_WRITE)
	}
}

func TestTheFirstOpenInTheMountFailsOnlyOnWhatIsNotARefusal(t *testing.T) {
	const dir = "/home/u/fastgd/you"
	if err := firstOpen(dir, nil); err != nil {
		t.Fatalf("an open that went through gave %v", err)
	}
	if err := firstOpen(dir, syscall.EACCES); err != nil {
		t.Fatalf("an open the kernel refused gave %v", err)
	}
	err := firstOpen(dir, syscall.ENOTCONN)
	if !errors.Is(err, syscall.ENOTCONN) || !strings.Contains(err.Error(), dir) {
		t.Fatalf("an open that failed gave %v", err)
	}
}
