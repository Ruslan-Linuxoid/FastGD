package daemon

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func TestTheIntervalsComeFromTheEnvironment(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	o, err := testOverrides(&config.Config{}, log)
	if got := intervals(o); err != nil || got != ([4]time.Duration{}) {
		t.Fatalf("with no variable the intervals are %v, %v; want none set", got, err)
	}
	t.Setenv(pollEveryEnv, "1s")
	t.Setenv(copyEveryEnv, "2s")
	t.Setenv(leastBackoffEnv, "500ms")
	t.Setenv(resealSpreadEnv, "6s")
	o, err = testOverrides(&config.Config{}, log)
	want := [4]time.Duration{time.Second, 2 * time.Second, 500 * time.Millisecond, 6 * time.Second}
	if got := intervals(o); err != nil || got != want {
		t.Fatalf("the intervals are %v, %v; want %v", got, err, want)
	}
	for _, v := range []string{"0s", "-1s", "soon"} {
		t.Setenv(copyEveryEnv, v)
		if _, err := testOverrides(&config.Config{}, log); err == nil {
			t.Errorf("%s=%q starts the daemon", copyEveryEnv, v)
		}
	}
}

func intervals(o overrides) [4]time.Duration {
	return [4]time.Duration{o.pollEvery, o.copyEvery, o.leastBackoff, o.resealSpread}
}

func TestTheFaultsOfTestsAreNotReadWithoutTheirTag(t *testing.T) {
	t.Setenv("FASTGD_DIE_AFTER", "move")
	t.Setenv("FASTGD_PAUSE_AT", "not a step")
	o, err := testOverrides(&config.Config{}, slog.New(slog.DiscardHandler))
	if err != nil || o.shelveFault != nil {
		t.Fatalf("the faults of tests were read: %v, a fault %v", err, o.shelveFault != nil)
	}
}
