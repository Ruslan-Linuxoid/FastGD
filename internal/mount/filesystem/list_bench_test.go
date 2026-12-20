//go:build testhooks

package filesystem_test

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func BenchmarkListOfALargeFolder(b *testing.B) {
	for _, c := range []struct {
		n, warm, cold int
		ceiling       time.Duration
	}{{10000, 3, 3, 500 * time.Millisecond}, {50000, 2, 0, 2500 * time.Millisecond}} {
		b.Run(strconv.Itoa(c.n), func(b *testing.B) {
			env := largeFolder(b, c.n)
			warm := timeListings(b, env, c.n, c.warm, false)
			cold := timeListings(b, env, c.n, c.cold, true)

			for b.Loop() {
				env.MustResolve("big")
			}
			report(b, "warm-ms/ls", warm, c.ceiling)
			report(b, "cold-ms/ls", cold, c.ceiling)
		})
	}
}

func largeFolder(b *testing.B, n int) *testenv.Env {
	b.Helper()
	env := testenv.New(b)
	dir := env.Emu.Mkdir(env.Emu.Root(), "big")
	for i := range n {
		env.Emu.Put(driveemulator.File{Name: fmt.Sprintf("f%06d.bin", i), Parents: []string{dir}})
	}
	env.Start()
	return env
}

func listAll(b *testing.B, env *testenv.Env, n int) {
	b.Helper()
	dir := env.MustResolve("big").Ino
	entries, err := env.FS.Nodes.ReadDir(dir)
	if err != nil {
		b.Fatal(err)
	}
	if len(entries) != n {
		b.Fatalf("big lists %d names, want %d", len(entries), n)
	}
	for _, e := range entries {
		if _, err := env.FS.Nodes.Lookup(dir, e.Name); err != nil {
			b.Fatal(err)
		}
	}
}

func timeListings(b *testing.B, env *testenv.Env, n, count int, cold bool) time.Duration {
	b.Helper()
	var took time.Duration
	for range count {
		if cold {
			env.Restart()
		}
		at := time.Now()
		listAll(b, env, n)
		took += time.Since(at)
	}
	if count == 0 {
		return 0
	}
	return took / time.Duration(count)
}

func report(b *testing.B, unit string, per, ceiling time.Duration) {
	b.Helper()
	if per == 0 {
		return
	}
	b.ReportMetric(float64(per.Microseconds())/1000, unit)
	if per >= ceiling {
		b.Fatalf("one listing takes %v, the ceiling is %v", per, ceiling)
	}
}
