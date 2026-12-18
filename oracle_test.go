package seqdiff

import (
	"errors"
	"math/rand"
	"testing"
)

// Independent oracle (from the adversarial review of PR #1): the LCS by full
// dynamic programming, checked against both engines, exhaustively on small
// pairs and at random, including the exact MaxD contract.

func oracleLCS(a, b []byte) int {
	t := make([][]int, len(a)+1)
	for i := range t {
		t[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	return t[0][0]
}

func oracleCheck(t *testing.T, name string, s Script, a, b []byte) {
	t.Helper()
	if err := Verify(s.Ops, a, b, eqb); err != nil {
		t.Fatalf("%s %q %q: %v", name, a, b, err)
	}
	var c int64
	for _, op := range s.Ops {
		if op.Kind == Insert || op.Kind == Delete {
			c++
		}
	}
	if c != s.Cost {
		t.Fatalf("%s %q %q: Cost %d but %d ins/del ops", name, a, b, s.Cost, c)
	}
	if string(Apply(s.Ops, a, b)) != string(b) {
		t.Fatalf("%s %q %q: Apply mismatch", name, a, b)
	}
}

// oracleMaxD asserts the MaxD contract for one pair at MaxD d-1, d and d+1:
// success exactly when the distance d fits, a returned cost never above MaxD,
// and a degraded call always returning a valid script.
func oracleMaxD(t *testing.T, a, b []byte, d int) {
	t.Helper()
	key := func(x byte) byte { return x }
	for _, md := range []int{d - 1, d, d + 1} {
		if md <= 0 {
			continue
		}
		o := &Options{MaxD: md}
		s, err := Myers(a, b, eqb, o)
		if (err == nil) != (d <= md) || (err != nil && !errors.Is(err, ErrLimit)) {
			t.Fatalf("Myers %q %q D=%d MaxD=%d: err %v", a, b, d, md, err)
		}
		if err == nil && (s.Cost != int64(d) || !s.Exact) {
			t.Fatalf("Myers %q %q D=%d MaxD=%d: cost %d exact %v", a, b, d, md, s.Cost, s.Exact)
		}
		p, err := Patience(a, b, key, o)
		if (err == nil) != (d <= md) || (err != nil && !errors.Is(err, ErrLimit)) {
			t.Fatalf("Patience %q %q D=%d MaxD=%d: err %v", a, b, d, md, err)
		}
		if err == nil {
			oracleCheck(t, "patience", p, a, b)
			if p.Cost > int64(md) {
				t.Fatalf("Patience %q %q D=%d MaxD=%d: cost %d over the cap", a, b, d, md, p.Cost)
			}
		}
		o = &Options{MaxD: md, Degrade: true}
		sd, err := Myers(a, b, eqb, o)
		if err != nil {
			t.Fatal(err)
		}
		oracleCheck(t, "myers degrade", sd, a, b)
		pd, err := Patience(a, b, key, o)
		if err != nil {
			t.Fatal(err)
		}
		oracleCheck(t, "patience degrade", pd, a, b)
		if d <= md {
			// Degrade only ever replaces a search that hit MaxD: within the
			// cap Myers returns the minimal script, exact, and Patience the
			// very script it returns without Degrade, never above the cap.
			if sd.Cost != int64(d) || !sd.Exact {
				t.Fatalf("myers degrade %q %q D=%d MaxD=%d: cost %d exact %v", a, b, d, md, sd.Cost, sd.Exact)
			}
			p0, err := Patience(a, b, key, &Options{MaxD: md})
			if err != nil {
				t.Fatal(err)
			}
			if pd.Cost != p0.Cost || pd.Exact != p0.Exact || pd.Cost > int64(md) {
				t.Fatalf("patience degrade %q %q D=%d MaxD=%d: cost %d exact %v, without Degrade %d %v",
					a, b, d, md, pd.Cost, pd.Exact, p0.Cost, p0.Exact)
			}
		}
	}
}

// Every pair of strings over {a,b,c} up to length 5 (4 under -short).
func TestOracleExhaustive(t *testing.T) {
	top := 5
	if testing.Short() {
		top = 4
	}
	var all [][]byte
	var gen func(p []byte)
	gen = func(p []byte) {
		all = append(all, append([]byte(nil), p...))
		if len(p) == top {
			return
		}
		for _, c := range []byte("abc") {
			gen(append(p, c))
		}
	}
	gen(nil)
	key := func(x byte) byte { return x }
	for _, a := range all {
		for _, b := range all {
			want := int64(len(a) + len(b) - 2*oracleLCS(a, b))
			s, err := Myers(a, b, eqb, nil)
			if err != nil {
				t.Fatal(err)
			}
			oracleCheck(t, "myers", s, a, b)
			if s.Cost != want || !s.Exact {
				t.Fatalf("Myers %q %q cost %d want %d", a, b, s.Cost, want)
			}
			p, err := Patience(a, b, key, nil)
			if err != nil {
				t.Fatal(err)
			}
			oracleCheck(t, "patience", p, a, b)
			if p.Cost < want || (p.Exact && p.Cost != want) {
				t.Fatalf("Patience %q %q cost %d exact %v want %d", a, b, p.Cost, p.Exact, want)
			}
			if len(a) <= 3 && len(b) <= 3 {
				oracleMaxD(t, a, b, int(want))
			}
		}
	}
}

// Random pairs of uneven length over small alphabets, with the MaxD sweep.
func TestOracleRandom(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	n := 4000
	if testing.Short() {
		n = 500
	}
	for it := 0; it < n; it++ {
		na, nb := r.Intn(60), r.Intn(200)
		if r.Intn(2) == 0 {
			na, nb = nb, na
		}
		al := 1 + r.Intn(5)
		a, b := randBytes(r, na, al), randBytes(r, nb, al)
		d := len(a) + len(b) - 2*oracleLCS(a, b)
		s, err := Myers(a, b, eqb, nil)
		if err != nil {
			t.Fatal(err)
		}
		oracleCheck(t, "myers", s, a, b)
		if s.Cost != int64(d) {
			t.Fatalf("Myers cost %d want %d", s.Cost, d)
		}
		if it%10 == 0 {
			oracleMaxD(t, a, b, d)
		}
	}
}

// Short random pairs where MaxD sits right at the distance, the case that
// exposed the empty-side shortcuts and Patience's per-gap budget.
func TestOracleMaxDRandomShort(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	n := 4000
	if testing.Short() {
		n = 500
	}
	for it := 0; it < n; it++ {
		a, b := randBytes(r, r.Intn(40), 1+r.Intn(6)), randBytes(r, r.Intn(40), 1+r.Intn(6))
		oracleMaxD(t, a, b, len(a)+len(b)-2*oracleLCS(a, b))
	}
}

// The review's repro: D=14 fits MaxD=14, but an anchored Degrade run used to
// degrade later gaps and return cost 18.
func TestPatienceDegradeWithinCap(t *testing.T) {
	a, b := []byte("bdfaaacfa"), []byte("ebfffadecaaeebd")
	oracleMaxD(t, a, b, 14)
	s, err := Patience(a, b, func(x byte) byte { return x }, &Options{MaxD: 14, Degrade: true})
	if err != nil || s.Cost != 14 {
		t.Fatalf("cost %d err %v, want 14", s.Cost, err)
	}
}

func TestMaxDEmptySide(t *testing.T) {
	for _, c := range []struct {
		a, b string
		maxD int
		ok   bool
	}{
		{"abc", "", 1, false}, {"abc", "", 3, true}, {"", "abcdef", 5, false},
		{"", "abcdef", 6, true}, {"aaaa", "a", 2, false}, {"aaaa", "a", 3, true},
		{"xaaaay", "xy", 3, false}, {"xaaaay", "xy", 4, true},
	} {
		a, b := []byte(c.a), []byte(c.b)
		s, err := Myers(a, b, eqb, &Options{MaxD: c.maxD})
		if (err == nil) != c.ok {
			t.Errorf("Myers(%q,%q,MaxD=%d) err = %v, ok want %v", c.a, c.b, c.maxD, err, c.ok)
		}
		if err == nil && s.Cost > int64(c.maxD) {
			t.Errorf("Myers(%q,%q,MaxD=%d) cost %d", c.a, c.b, c.maxD, s.Cost)
		}
	}
}
