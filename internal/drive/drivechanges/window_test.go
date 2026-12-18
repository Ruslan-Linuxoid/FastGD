//go:build testhooks

package drivechanges_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const pollWindowPage = 4096

func (s *stand) outdatedRow() (stored.Item, []byte) {
	s.t.Helper()
	id := s.emu.WriteFile(s.emu.Root(), "f.bin", testenv.RandomBytes(4*pollWindowPage, 1921))
	s.start()
	it := s.mustAt("f.bin")
	next := testenv.RandomBytes(4*pollWindowPage, 1922)
	s.emu.Update(id, func(f *driveemulator.File) { f.Content = next })
	s.poll()
	return it, next
}

func TestAFirstWriteOnARowAPollOutdatedBuildsOnTheNewVersion(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		it, next := s.outdatedRow()
		data := testenv.RandomBytes(pollWindowPage, 1923)
		if err := s.write(it, pollWindowPage, data); err != nil {
			t.Fatal(err)
		}
		want := bytes.Clone(next)
		copy(want[pollWindowPage:], data)
		if !bytes.Equal(s.read(), want) {
			t.Fatal("the write built on other bytes than the version the poll brought")
		}
	})
}

func TestACutOnARowAPollOutdatedKeepsTheNewVersion(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		it, next := s.outdatedRow()
		if err := s.truncate(it, 2*pollWindowPage); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(s.read(), next[:2*pollWindowPage]) {
			t.Fatal("the cut kept other bytes than those of the version the poll brought")
		}
	})
}

func TestAFetchIntoContentAPollReplacedIsStale(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "f.bin", testenv.RandomBytes(4*pollWindowPage, 1924))
		s.start()
		it := s.mustAt("f.bin")
		gen, err := s.cache.Generation(it.Ino)
		if err != nil {
			t.Fatal(err)
		}
		s.emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(4*pollWindowPage, 1925) })
		s.poll()
		file := s.edits.FileOf(it)
		file.Gen = gen
		fetchErr := s.cache.Fetch(context.Background(), file, [][2]int64{{0, file.Size}})
		checkErr := s.cache.Check(context.Background(), file)
		if !errors.Is(fetchErr, contentcache.ErrStale) || !errors.Is(checkErr, contentcache.ErrStale) {
			t.Fatalf("fetch %v, check %v; want both stale", fetchErr, checkErr)
		}
		if used := s.cache.Room().Used(); used != 0 {
			t.Fatalf("the cache counts %d bytes after a stale fetch", used)
		}
	})
}

func TestAPollBeforeTheFetchOfAFirstWriteLeavesItOnTheNewVersion(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "f.bin", testenv.RandomBytes(4*pollWindowPage, 1926))
		s.start()
		next := testenv.RandomBytes(4*pollWindowPage, 1927)
		var once sync.Once
		s.edits.BeforeFetch(func() {
			once.Do(func() {
				s.emu.Update(id, func(f *driveemulator.File) { f.Content = next })
				s.poll()
			})
		})
		data := testenv.RandomBytes(pollWindowPage, 1928)
		if err := s.write(s.mustAt("f.bin"), pollWindowPage, data); err != nil {
			t.Fatal(err)
		}
		want := bytes.Clone(next)
		copy(want[pollWindowPage:], data)
		if !bytes.Equal(s.read(), want) {
			t.Fatal("the write built on other bytes than the version the poll brought")
		}
	})
}

func (s *stand) inPollWindow(fn func()) (wait func()) {
	done := make(chan struct{})
	var once atomic.Bool
	s.fault = func(string) error {
		if once.Swap(true) {
			return nil
		}
		go func() {
			fn()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
		return nil
	}
	return func() { <-done }
}

func TestAFirstWriteOfTheKeeperInTheWindowOfAPollBuildsOnTheNewVersion(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "f.bin", testenv.RandomBytes(4<<12, 1961))
		s.start()
		it := s.mustAt("f.bin")
		next := testenv.RandomBytes(4<<12, 1962)
		s.emu.Update(id, func(f *driveemulator.File) { f.Content = next })
		var err error
		data := testenv.RandomBytes(1<<12, 1963)
		wait := s.inPollWindow(func() { err = s.write(it, 1<<12, data) })
		s.poll()
		wait()
		if err != nil {
			t.Fatal(err)
		}
		want := bytes.Clone(next)
		copy(want[1<<12:], data)
		if !bytes.Equal(s.read(), want) {
			t.Fatal("the write in the window of the poll built on other bytes than the new version")
		}
	})
}

func TestAPollDropsTheCachedContentOfAFileChangedInDrive(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "f.bin", testenv.RandomBytes(4*pollWindowPage, 1931))
		s.start()
		s.read()
		if s.cache.Room().Used() == 0 {
			t.Fatal("a whole read of f.bin cached nothing")
		}
		next := testenv.RandomBytes(4*pollWindowPage, 1932)
		s.emu.Update(id, func(f *driveemulator.File) { f.Content = next })
		s.poll()
		if used := s.cache.Room().Used(); used != 0 {
			t.Fatalf("the old version holds %d bytes of the cache after the poll", used)
		}
		if !bytes.Equal(s.read(), next) {
			t.Fatal("a read after the poll got other bytes than the new version")
		}
	})
}

func (s *stand) write(it stored.Item, off int64, data []byte) error {
	return drivechanges.Edit(context.Background(), s.Changes, it.ID, func() error {
		return s.edits.Changes.Write(context.Background(), it, off, data)
	})
}

func (s *stand) truncate(it stored.Item, size int64) error {
	return drivechanges.Edit(context.Background(), s.Changes, it.ID, func() error {
		return s.edits.Changes.Truncate(context.Background(), it, size)
	})
}
