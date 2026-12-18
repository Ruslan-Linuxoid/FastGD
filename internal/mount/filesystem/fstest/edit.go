//go:build testhooks

package fstest

import (
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func RequireRanges(t *testing.T, env *testenv.Env, want ...string) {
	t.Helper()
	got := MediaRanges(env)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("downloads %v, want %v", got, want)
	}
}
