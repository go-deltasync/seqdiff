package seqdiff

import "testing"

// This file sorts before the others on purpose: go test runs tests in file
// order, and a guard-less anchors() panics, which would otherwise take down
// the run in an earlier test before this assertion could name the cause.
func TestAnchorsNoCandidates(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("anchors without candidates panicked: %v", r)
		}
	}()
	a, b := []int{1, 1, 2, 2}, []int{2, 2, 1, 1}
	p := &patience[int]{m: newMyers(a, b, func(x, y int) bool { return x == y }, nil)}
	if got := p.anchors(0, 4, 0, 4); got != nil {
		t.Errorf("anchors = %v, want nil", got)
	}
}
