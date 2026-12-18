package roothelper

import (
	"testing"
)

func TestAChangeBeforeTheWatchIsSetIsToldOf(t *testing.T) {
	t.Parallel()
	var w watchStand
	w = newWatchStandOf(t, func(th *testHelper) {
		th.fault = on(stepBeforeWatch, func(string) { w.put(t, map[string]string{"a.txt": "changed"}) })
	})
	w.watch(t, w.place)
	if ev := w.next(t, "a write before the watch was set"); ev.Root != w.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
}
