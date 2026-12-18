package reseal

import (
	"testing"
	"time"
)

func TestTheSealingAnewSpreadsOverAMinuteUnlessSet(t *testing.T) {
	t.Parallel()
	if got := sendSpan(0); got != time.Minute {
		t.Errorf("the span is %v by default, want a minute", got)
	}
	if got := sendSpan(6 * time.Second); got != 6*time.Second {
		t.Errorf("the span set to 6s is %v", got)
	}
}
