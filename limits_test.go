package seqdiff

import (
	"errors"
	"math"
	"math/rand"
	"testing"

	"github.com/go-simd/levenshtein"
)

func TestSmallTable(t *testing.T) {
	for _, c := range []struct {
		n, m int
		want bool
	}{
		{0, 0, true}, {63, 63, true}, {64, 63, false}, {63, 64, false},
		{4095, 0, true}, {4096, 0, false}, {0, 4095, true},
		// (n+1)*(m+1) wraps to 0 on 32-bit for these.
		{65535, 65535, false}, {1<<31 - 9, 1<<31 - 9, false},
	} {
		if got := smallTable(c.n, c.m); got != c.want {
			t.Errorf("smallTable(%d,%d) = %v, want %v", c.n, c.m, got, c.want)
		}
	}
}

func TestAlignAroundSmallTableBoundary(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	for _, n := range []int{62, 63, 64, 65, 200} {
		a, b := randBytes(r, n, 4), randBytes(r, 63, 4)
		s, err := Align(a, b, lev(a, b), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := Verify(s.Ops, a, b, eqb); err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		if want := int64(levenshtein.Distance(a, b)); s.Cost != want {
			t.Fatalf("n=%d: cost %d, want %d", n, s.Cost, want)
		}
	}
}

func TestAlignLimitSeam(t *testing.T) {
	old := alignLimit
	alignLimit = 10
	t.Cleanup(func() { alignLimit = old })
	c := Costs[int]{Sub: func(x, y int) int { return 0 }}
	for _, k := range []struct {
		a, b int
		bad  bool
	}{{11, 0, true}, {0, 11, true}, {11, 11, true}, {10, 10, false}, {10, 0, false}} {
		_, err := Align(make([]int, k.a), make([]int, k.b), c, nil)
		if errors.Is(err, ErrTooLarge) != k.bad {
			t.Errorf("Align(%d,%d) = %v, refusal want %v", k.a, k.b, err, k.bad)
		}
	}
}

// The real constants must leave room for every size sum and product the
// algorithms form, even where int is 32 bits.
func TestRealLimitsDoNotWrap(t *testing.T) {
	const intMax = int64(math.MaxInt32)
	if int64(maxLen)+int64(maxLen) < intMax {
		t.Fatal("maxLen unexpectedly small")
	}
	if int64(maxAlign) >= intMax/2 {
		t.Fatalf("maxAlign %d too large for 2*(n+1)", maxAlign)
	}
	if 2*int64(maxLen)+3 > 1<<62 {
		t.Fatal("myers table size overflows int64")
	}
	if err := checkLen(maxAlign, maxAlign); err == nil && int64(maxAlign)*2 > intMax {
		t.Fatal("Align limit not enforced")
	}
}

func TestMaxDExact(t *testing.T) {
	for _, c := range []struct {
		a, b string
		maxD int
		ok   bool
	}{
		{"a", "b", 1, false}, {"a", "b", 2, true},
		{"a", "ab", 1, true},
		{"abc", "xyz", 5, false}, {"abc", "xyz", 6, true},
		{"abc", "xyz", 3, false}, {"abc", "xyz", 4, false},
		{"abcd", "xbcz", 3, false}, {"abcd", "xbcz", 4, true},
		{"abc", "ab", 1, true}, {"abc", "xab", 2, true}, {"abc", "xab", 1, false},
		{"a", "b", math.MaxInt, true},
	} {
		a, b := []byte(c.a), []byte(c.b)
		s, err := Myers(a, b, eqb, &Options{MaxD: c.maxD})
		if c.ok != (err == nil) || (!c.ok && !errors.Is(err, ErrLimit)) {
			t.Errorf("Myers(%q,%q,MaxD=%d) err = %v, ok want %v", c.a, c.b, c.maxD, err, c.ok)
			continue
		}
		if c.ok && (!s.Exact || s.Cost > int64(c.maxD)) {
			t.Errorf("Myers(%q,%q,MaxD=%d) cost %d exact %v", c.a, c.b, c.maxD, s.Cost, s.Exact)
		}
		if !c.ok {
			checkMyers(t, a, b, &Options{MaxD: c.maxD, Degrade: true})
		}
	}
}
