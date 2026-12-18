package sparse

import "testing"

func TestUnitsOfHolesTheCacheCountsBy(t *testing.T) {
	t.Parallel()
	const kib = 1 << 10
	for unit, want := range map[int64]bool{
		4 * kib: true, 64 * kib: true, 384 * kib: true, 1024 * kib: true, 16 * 1024 * kib: true,
		2 * kib: false, 6000: false, 32 * 1024 * kib: false,
	} {
		if got := Countable(unit); got != want {
			t.Errorf("counting by units of %d bytes: %v, want %v", unit, got, want)
		}
	}
}
