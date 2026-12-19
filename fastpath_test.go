package seqdiff

import (
	"reflect"
	"testing"
)

// guarded runs f and turns a panic into a test failure, so that a guard
// removed by mistake is reported as a wrong behaviour rather than as luck.
func guarded(t *testing.T, what string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s: panicked: %v", what, r)
		}
	}()
	f()
}

// TestSnakePaths asserts which comparison each path uses: the interned
// classes when set (eq must not be called), eq otherwise.
func TestSnakePaths(t *testing.T) {
	a := []string{"x", "y", "z", "q"}
	b := []string{"x", "y", "z", "w"}
	calls := 0
	eq := func(p, q string) bool { calls++; return p == q }

	// eq path: ia is nil.
	m := newMyers(a, b, eq, nil)
	guarded(t, "eq path", func() {
		if !m.same(0, 0) || m.same(3, 3) {
			t.Fatal("same: wrong answer on the eq path")
		}
		if got := m.fsnake(0, 0, 0, 0, 4, 4); got != 3 {
			t.Fatalf("fsnake eq path = %d, want 3", got)
		}
		// backward: a[3]=q vs b[3]=w differ, so 0.
		if got := m.bsnake(4, 4, 0, 0, 4, 4); got != 0 {
			t.Fatalf("bsnake eq path = %d, want 0", got)
		}
		if got := m.bsnake(3, 3, 0, 0, 3, 3); got != 3 {
			t.Fatalf("bsnake eq path (prefix) = %d, want 3", got)
		}
	})
	if calls == 0 {
		t.Fatal("eq path never called eq")
	}

	// class path: classes disagree with eq on purpose (eq says everything
	// matches), so only the classes can give the expected answers.
	calls = 0
	always := func(p, q string) bool { calls++; return true }
	ia := []int32{0, 1, 2, 3}
	ib := []int32{0, 1, 2, 4}
	m = newMyers(a, b, always, nil)
	m.ia, m.ib = ia, ib
	guarded(t, "class path", func() {
		if !m.same(0, 0) || m.same(3, 3) {
			t.Fatal("same: classes not used")
		}
		if got := m.fsnake(0, 0, 0, 0, 4, 4); got != 3 {
			t.Fatalf("fsnake class path = %d, want 3", got)
		}
		if got := m.bsnake(4, 4, 0, 0, 4, 4); got != 0 {
			t.Fatalf("bsnake class path = %d, want 0", got)
		}
		if got := m.bsnake(3, 3, 0, 0, 3, 3); got != 3 {
			t.Fatalf("bsnake class path (prefix) = %d, want 3", got)
		}
	})
	if calls != 0 {
		t.Fatalf("class path called eq %d times", calls)
	}
}

// TestKeyedNoDiscard asserts the undiscarded result (every element has a
// counterpart) equals plain Myers, and that a MaxD no larger than the
// discards falls back to the whole input with the same cost as Myers.
func TestKeyedNoDiscard(t *testing.T) {
	id := func(s string) string { return s }
	eq := func(x, y string) bool { return x == y }
	a := []string{"a", "b", "c", "a", "b", "b", "a"}
	b := []string{"c", "b", "a", "b", "a", "c", "a"}
	var want, got Script
	var err error
	guarded(t, "no discard", func() {
		want, err = Myers(a, b, eq, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err = MyersKeyed(a, b, id, nil)
		if err != nil {
			t.Fatal(err)
		}
	})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keyed %+v != myers %+v", got, want)
	}

	// Discards present: a has 2 unique, b has 1; MaxD 3 equals the discards.
	a2 := []string{"u1", "a", "u2", "b"}
	b2 := []string{"a", "b", "v1"}
	guarded(t, "discard", func() {
		s, err := MyersKeyed(a2, b2, id, nil)
		if err != nil {
			t.Fatal(err)
		}
		if s.Cost != 3 || len(s.Ops) != 5 {
			t.Fatalf("discard result %+v, want cost 3 and 5 ops", s)
		}
		s, err = MyersKeyed(a2, b2, id, &Options{MaxD: 3})
		if err != nil || s.Cost != 3 {
			t.Fatalf("MaxD=3: %+v, %v", s, err)
		}
	})
}
