//go:build testhooks

package drivechanges_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
)

func TestAWriteOverASpoiledCacheWaitsForNoDropOfTheBackground(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		content := testenv.RandomBytes(2*pollWindowPage, 1931)
		s.emu.WriteFile(s.emu.Root(), "f.bin", content)
		s.start()
		s.read()
		it := s.mustAt("f.bin")

		path := s.cache.Path(it.ID)
		s.close()
		spoiled := bytes.Clone(content)
		spoiled[len(spoiled)-1] ^= 0xff
		if err := os.WriteFile(path, spoiled, 0o600); err != nil {
			t.Fatal(err)
		}
		s.open()
		release := make(chan struct{})
		s.fault = func(step string) error {
			if step == drivechanges.FaultMixed {
				<-release
			}
			return nil
		}
		defer close(release)
		data := testenv.RandomBytes(pollWindowPage, 1932)
		if err := s.write(it, 0, data); err != nil {
			t.Fatalf("the write over the spoiled cache: %v", err)
		}
		want := bytes.Clone(content)
		copy(want, data)
		if !bytes.Equal(s.read(), want) {
			t.Fatal("the file is not the bytes of Drive with the write")
		}
	})
}
