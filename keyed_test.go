package seqdiff

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
)

func idb(x byte) byte { return x }

func keyedCheck(t *testing.T, s Script, a, b []byte, d int) {
	t.Helper()
	oracleCheck(t, "keyed", s, a, b)
	if s.Cost != int64(d) || !s.Exact {
		t.Fatalf("MyersKeyed %q %q cost %d exact %v, want %d", a, b, s.Cost, s.Exact, d)
	}
}

// keyedMaxD asserts the MaxD contract of MyersKeyed at d-1, d and d+1, with
// and without Degrade, as oracleMaxD does for Myers.
func keyedMaxD(t *testing.T, a, b []byte, d int) {
	t.Helper()
	for _, md := range []int{d - 1, d, d + 1} {
		if md <= 0 {
			continue
		}
		s, err := MyersKeyed(a, b, idb, &Options{MaxD: md})
		if (err == nil) != (d <= md) || (err != nil && !errors.Is(err, ErrLimit)) {
			t.Fatalf("MyersKeyed %q %q D=%d MaxD=%d: err %v", a, b, d, md, err)
		}
		if err == nil {
			keyedCheck(t, s, a, b, d)
		}
		sd, err := MyersKeyed(a, b, idb, &Options{MaxD: md, Degrade: true})
		if err != nil {
			t.Fatal(err)
		}
		oracleCheck(t, "keyed degrade", sd, a, b)
		if d <= md && (sd.Cost != int64(d) || !sd.Exact) {
			t.Fatalf("keyed degrade %q %q D=%d MaxD=%d: cost %d exact %v", a, b, d, md, sd.Cost, sd.Exact)
		}
		if d > md && sd.Cost < int64(d) {
			t.Fatalf("keyed degrade %q %q D=%d MaxD=%d: cost %d below the distance", a, b, d, md, sd.Cost)
		}
	}
}

func allStrings(alpha string, top int) [][]byte {
	var all [][]byte
	var gen func(p []byte)
	gen = func(p []byte) {
		all = append(all, append([]byte(nil), p...))
		if len(p) == top {
			return
		}
		for _, c := range []byte(alpha) {
			gen(append(p, c))
		}
	}
	gen(nil)
	return all
}

// Every pair over {a,b,c} up to length 5 (4 under -short) and over {a,b,c,d}
// up to length 4 (3 under -short): the script is valid and its cost equals the
// dynamic-programming distance, so discarding elements with no counterpart
// lost no minimality.
func TestKeyedExhaustive(t *testing.T) {
	for _, c := range []struct {
		alpha    string
		top, low int
	}{{"abc", 5, 4}, {"abcd", 4, 3}} {
		top := c.top
		if testing.Short() {
			top = c.low
		}
		all := allStrings(c.alpha, top)
		for _, a := range all {
			for _, b := range all {
				d := len(a) + len(b) - 2*oracleLCS(a, b)
				s, err := MyersKeyed(a, b, idb, nil)
				if err != nil {
					t.Fatal(err)
				}
				keyedCheck(t, s, a, b, d)
				if len(a) <= 3 && len(b) <= 3 {
					keyedMaxD(t, a, b, d)
				}
			}
		}
	}
}

// Adversarial: mostly unique elements (so most are discarded), a few shared.
func TestKeyedManyUnique(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	for it := 0; it < 3000; it++ {
		// Alphabet bigger than either side: most classes occur on one side.
		na, nb := r.Intn(40), r.Intn(40)
		al := 1 + r.Intn(250)
		a, b := randBytes(r, na, al), randBytes(r, nb, al)
		d := len(a) + len(b) - 2*oracleLCS(a, b)
		s, err := MyersKeyed(a, b, idb, nil)
		if err != nil {
			t.Fatal(err)
		}
		keyedCheck(t, s, a, b, d)
		keyedMaxD(t, a, b, d)
	}
}

func TestKeyedRandomLong(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	n := 600
	if testing.Short() {
		n = 100
	}
	for it := 0; it < n; it++ {
		na, nb := r.Intn(300), r.Intn(300)
		al := 1 + r.Intn(12)
		a, b := randBytes(r, na, al), randBytes(r, nb, al)
		d := len(a) + len(b) - 2*oracleLCS(a, b)
		s, err := MyersKeyed(a, b, idb, nil)
		if err != nil {
			t.Fatal(err)
		}
		keyedCheck(t, s, a, b, d)
	}
}

// The script agrees with Myers called with the same equality, on a non-byte
// element type, and a nil Options is the same as an empty one.
func TestKeyedStrings(t *testing.T) {
	a := []string{"x", "a", "b", "c", "y", "b", "c", "z"}
	b := []string{"a", "q", "b", "c", "b", "c", "w"}
	id := func(s string) string { return s }
	s, err := MyersKeyed(a, b, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Myers(a, b, func(x, y string) bool { return x == y }, &Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Cost != m.Cost || !s.Exact {
		t.Fatalf("keyed cost %d exact %v, Myers %d", s.Cost, s.Exact, m.Cost)
	}
	if err := Verify(s.Ops, a, b, func(x, y string) bool { return x == y }); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(Apply(s.Ops, a, b)); got != fmt.Sprint(b) {
		t.Fatalf("Apply = %v", got)
	}
}

func TestKeyedEmptyAndTooLarge(t *testing.T) {
	s, err := MyersKeyed(nil, []byte("ab"), idb, nil)
	if err != nil || s.Cost != 2 || len(s.Ops) != 2 {
		t.Fatalf("empty a: %+v %v", s, err)
	}
	s, err = MyersKeyed([]byte("ab"), nil, idb, nil)
	if err != nil || s.Cost != 2 || len(s.Ops) != 2 {
		t.Fatalf("empty b: %+v %v", s, err)
	}
	old := lenLimit
	lenLimit = 3
	t.Cleanup(func() { lenLimit = old })
	if _, err := MyersKeyed([]byte("abc"), []byte("abc"), idb, nil); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

// Discarded elements alone reach MaxD: the search runs on the whole input and
// the bound is still exact (D=3: "xyz" has no counterpart; MaxD=3 succeeds,
// MaxD=2 does not).
func TestKeyedBudgetBelowDiscards(t *testing.T) {
	a, b := []byte("xyzab"), []byte("ab")
	for md, ok := range map[int]bool{2: false, 3: true, 4: true} {
		s, err := MyersKeyed(a, b, idb, &Options{MaxD: md})
		if (err == nil) != ok {
			t.Fatalf("MaxD=%d: err %v, want ok=%v", md, err, ok)
		}
		if err == nil && s.Cost != 3 {
			t.Fatalf("MaxD=%d: cost %d", md, s.Cost)
		}
	}
}
