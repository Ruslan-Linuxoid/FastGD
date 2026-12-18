package diskio

import (
	"testing"
	"testing/synctest"
)

func TestASlotFreedOutsideABubbleGoesToACallInIt(t *testing.T) {
	g := newGate(2)
	g.take(Background)
	inBubble := make(chan struct{})
	got := make(chan struct{})
	go func() {
		<-inBubble
		until(g, func() bool { return len(g.waiting[Background]) == 1 })
		g.give()
	}()
	synctest.Test(t, func(_ *testing.T) {
		go func() {
			_ = g.run(Background, func() error { return nil })
			close(got)
		}()
		close(inBubble)

		<-got
	})
}

func TestARoundEndedOutsideABubbleLetsTheNextOneInItGo(t *testing.T) {
	g := newGate(2)
	k := file{dev: 1, ino: 3}
	started, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- g.syncFile(k, Program, func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started
	got := make(chan error, 1)
	go func() {
		until(g, func() bool { return g.syncs[k].next != nil && g.syncs[k].next.led })
		close(release)
	}()
	synctest.Test(t, func(t *testing.T) {
		go func() { got <- g.syncFile(k, Program, func() error { return nil }) }()

		if err := <-got; err != nil {
			t.Error(err)
		}
	})
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}
