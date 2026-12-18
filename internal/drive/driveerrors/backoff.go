package driveerrors

import (
	"math/rand/v2"
	"time"
)

func Backoff(n int, least, most time.Duration) time.Duration {
	d := most

	const doublings = 20
	if n < doublings {
		d = min(least<<(n-1), most)
	}

	const spread = 5
	lo, hi := d, min(d+d/spread, most)
	if d == most {
		lo = most - most/spread
	}

	return lo + time.Duration(rand.Int64N(int64(hi-lo)+1))
}
