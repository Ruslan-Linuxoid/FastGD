package kernelview

import "testing"

func TestAnItemIsOpenWhileAHandleIs(t *testing.T) {
	t.Parallel()
	var open Handles[string]
	one, two := "first", "second"
	first, second := open.Add(7, &one), open.Add(7, &two)
	if first == second {
		t.Fatal("two handles of one item share a number")
	}
	if h, ok := open.Get(second); !ok || h != &two {
		t.Fatalf("the handle reads through %v, %v", h, ok)
	}
	if h, ok := open.Remove(first); !ok || h != &one || !open.Opened(7) {
		t.Fatalf("closing one handle of two gave %v, %v, and the item open %v", h, ok, open.Opened(7))
	}
	if _, ok := open.Remove(first); ok {
		t.Error("a handle closed before closes again")
	}
	open.Remove(second)
	if open.Opened(7) {
		t.Error("an item counts as open with no handle of it")
	}
	if _, ok := open.Get(second); ok {
		t.Error("a closed handle still reads")
	}
}
