package volume

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func (s *stand) mounts(t *testing.T, name string) {
	t.Helper()
	dev, err := s.mount(name, false)
	if err != nil {
		t.Fatalf("mount at %q: %v", name, err)
	}
	dev.Close()
}

func (s *stand) refuses(t *testing.T, name, why string) {
	t.Helper()
	if dev, err := s.mount(name, false); err == nil {
		dev.Close()
		t.Errorf("the volume was mounted at %q, %s", name, why)
	}
}

func TestTheVolumeGoesRightInMountInAlone(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	for _, name := range []string{"", ".", "..", "a/b", "../out", "x\x00"} {
		s.refuses(t, name, "no name of a folder")
	}
	s.mounts(t, "you")
	want := filepath.Join(s.MountIn, "you")
	if len(s.volumes) != 1 || s.volumes[0] != want {
		t.Fatalf("mounted at %q, want only %s", s.volumes, want)
	}
	fi, err := os.Stat(want)

	if err != nil || fi.Mode().Perm() != 0o755 || fi.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		t.Fatalf("the folder of the volume is %v, %v; want the owner's, of dir_mode", fi, err)
	}
}

func TestAMountInThatIsNotThereIsMadeForTheOwner(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.MountIn = filepath.Join(s.MountIn, "fastgd")
	s.DirMode = 0o775
	s.mounts(t, "you")
	if fi, err := os.Stat(s.MountIn); err != nil || fi.Mode().Perm() != 0o775 {
		t.Fatalf("mount_in is %v, %v", fi, err)
	}
	if len(s.volumes) != 1 || s.volumes[0] != filepath.Join(s.MountIn, "you") {
		t.Fatalf("mounted at %q", s.volumes)
	}
}

func TestNoVolumeGoesWhereTheOwnerOwnsNothing(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(s.MountIn, "link")); err != nil {
		t.Fatal(err)
	}
	s.refuses(t, "link", "through a link")
	s.Owner++
	s.refuses(t, "you", "in a mount_in of another user")

	if _, err := s.mount("you", false); err == nil || !strings.Contains(err.Error(), s.MountIn) ||
		!strings.Contains(err.Error(), "take uid and gid out of the config, or set mount_in, then run fastgd") {
		t.Errorf("the refusal of a mount_in of another user tells %v", err)
	}
	if len(s.volumes) != 0 {
		t.Fatalf("mounted at %q", s.volumes)
	}
}

func TestADeadVolumeIsClearedAndALiveOneKept(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.mounts(t, "me")
	s.refuses(t, "me", "over a live one")
	at := filepath.Join(s.MountIn, "me")
	s.dead[at] = true
	s.mounts(t, "me")
	if len(s.unmounted) != 1 || s.unmounted[0] != at || len(s.volumes) != 2 {
		t.Fatalf("unmounted %q, mounted %q", s.unmounted, s.volumes)
	}
}

func TestOnlyTheVolumeIsTakenDown(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.mounts(t, "you")
	if err := os.Mkdir(filepath.Join(s.MountIn, "other"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	s.ours[out] = true
	for _, name := range []string{"other", "..", "", "../" + filepath.Base(out)} {
		if _, err := s.unmount(name); err == nil {
			t.Errorf("%q was taken down", name)
		}
	}
	if _, err := s.unmount("you"); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(s.MountIn, "you"); len(s.unmounted) != 1 || s.unmounted[0] != want {
		t.Fatalf("taken down %q, want only %s", s.unmounted, want)
	}
}

func TestTheVolumeComesOverItsConnection(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	c, ours, done := serving(t, s)
	dev, err := c.Mount("you", false)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := dev.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		t.Fatalf("the device that came is %v, %v", fi, err)
	}
	dev.Close()
	if _, err := c.Mount("..", false); err == nil || !strings.Contains(err.Error(), "no name of a folder") {
		t.Fatalf("a refused mount answered %v", err)
	}
	if _, err := c.Unmount("you"); err != nil {
		t.Fatal(err)
	}
	ours.Close()
	if err := <-done; err != nil {
		t.Fatalf("Root ended with %v", err)
	}
	if len(s.volumes) != 1 || len(s.unmounted) != 1 {
		t.Fatalf("mounted %q, taken down %q", s.volumes, s.unmounted)
	}
}

func TestTheDaemonLearnsItsVolumeWasDetached(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.busy[filepath.Join(s.MountIn, "busy")] = true
	c, ours, done := serving(t, s)
	for name, want := range map[string]bool{"busy": true, "free": false} {
		dev, err := c.Mount(name, false)
		if err != nil {
			t.Fatal(err)
		}
		dev.Close()
		if detached, err := c.Unmount(name); err != nil || detached != want {
			t.Errorf("the unmount of %s answered detached %v, %v; want %v", name, detached, err, want)
		}
	}
	ours.Close()
	if err := <-done; err != nil {
		t.Fatalf("Root ended with %v", err)
	}
}

func serving(t *testing.T, s *stand) (*Client, *os.File, <-chan error) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := os.NewFile(uintptr(fds[0]), "daemon"), os.NewFile(uintptr(fds[1]), "helper")
	done := make(chan error, 1)
	go func() { done <- s.Serve(theirs) }()
	return NewClient(ours), ours, done
}

func TestASwapOfMountInLeadsNoTakeDownOutOfIt(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	s.mounts(t, "you")
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, "you"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.ours[filepath.Join(out, "you")] = true
	moved := s.MountIn + "-moved"
	s.looked = func() {
		s.looked = nil
		if err := os.Rename(s.MountIn, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(out, s.MountIn); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.unmount("you"); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(moved, "you"); len(s.unmounted) != 1 || s.unmounted[0] != want {
		t.Fatalf("taken down %q, want only %s", s.unmounted, want)
	}
}
