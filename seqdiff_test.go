package seqdiff

import (
	"errors"
	"math/rand"
	"slices"
	"testing"

	"github.com/go-simd/levenshtein"
)

func eqb(x, y byte) bool { return x == y }

// lcsLen is the O(NM) reference for the LCS length.
func lcsLen(a, b []byte) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			switch {
			case a[i-1] == b[j-1]:
				cur[j] = prev[j-1] + 1
			default:
				cur[j] = max(prev[j], cur[j-1])
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func randBytes(r *rand.Rand, n, alpha int) []byte {
	s := make([]byte, n)
	for i := range s {
		s[i] = byte('a' + r.Intn(alpha))
	}
	return s
}

func checkMyers(t *testing.T, a, b []byte, o *Options) Script {
	t.Helper()
	s, err := Myers(a, b, eqb, o)
	if err != nil {
		t.Fatalf("Myers(%q,%q): %v", a, b, err)
	}
	if err := Verify(s.Ops, a, b, eqb); err != nil {
		t.Fatalf("Myers(%q,%q): %v", a, b, err)
	}
	if got := Apply(s.Ops, a, b); !slices.Equal(got, b) {
		t.Fatalf("Apply = %q, want %q", got, b)
	}
	return s
}

func TestMyersMinimal(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for it := 0; it < 3000; it++ {
		a := randBytes(r, r.Intn(40), 1+r.Intn(5))
		b := randBytes(r, r.Intn(40), 1+r.Intn(5))
		s := checkMyers(t, a, b, nil)
		want := int64(len(a) + len(b) - 2*lcsLen(a, b))
		if s.Cost != want || !s.Exact {
			t.Fatalf("Myers(%q,%q) cost %d exact %v, want %d", a, b, s.Cost, s.Exact, want)
		}
		var n int64
		for _, op := range s.Ops {
			if op.Kind == Insert || op.Kind == Delete {
				n++
			}
		}
		if n != s.Cost {
			t.Fatalf("Cost %d but %d edits", s.Cost, n)
		}
	}
}

func TestMyersEdits(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for it := 0; it < 200; it++ {
		a := randBytes(r, 500+r.Intn(500), 20)
		b := slices.Clone(a)
		for e := 0; e < 1+r.Intn(30); e++ {
			p := r.Intn(len(b))
			switch r.Intn(3) {
			case 0:
				b = slices.Delete(b, p, p+1)
			case 1:
				b = slices.Insert(b, p, byte('a'+r.Intn(20)))
			default:
				b[p] = byte('a' + r.Intn(20))
			}
		}
		s := checkMyers(t, a, b, nil)
		if want := int64(len(a) + len(b) - 2*lcsLen(a, b)); s.Cost != want {
			t.Fatalf("cost %d, want %d", s.Cost, want)
		}
	}
}

func TestMyersTolerance(t *testing.T) {
	a := []float64{1.0, 2.0, 3.0, 4.0}
	b := []float64{1.001, 2.5, 3.0004, 4.001}
	near := func(x, y float64) bool { return x-y < 0.01 && y-x < 0.01 }
	s, err := Myers(a, b, near, nil)
	if err != nil || s.Cost != 2 {
		t.Fatalf("cost %d err %v, want 2", s.Cost, err)
	}
}

func TestMyersLimit(t *testing.T) {
	a := []byte("aaaaaaaaaaaaaaaaaaaa")
	b := []byte("bbbbbbbbbbbbbbbbbbbb")
	if _, err := Myers(a, b, eqb, &Options{MaxD: 4}); !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v, want ErrLimit", err)
	}
	s := checkMyers(t, a, b, &Options{MaxD: 4, Degrade: true})
	if s.Exact {
		t.Fatal("degraded script claims Exact")
	}
	// A cap that is large enough changes nothing.
	s = checkMyers(t, a, b, &Options{MaxD: 40})
	if !s.Exact || s.Cost != 40 {
		t.Fatalf("cost %d exact %v", s.Cost, s.Exact)
	}
}

func TestTooLarge(t *testing.T) {
	if err := checkLen(maxLen, 1); !errors.Is(err, ErrTooLarge) {
		t.Fatal("want ErrTooLarge")
	}
	if err := checkLen(maxLen+1, 0); !errors.Is(err, ErrTooLarge) {
		t.Fatal("want ErrTooLarge")
	}
	if err := checkLen(1<<20, 1<<20); err != nil {
		t.Fatal(err)
	}
}

func TestPatience(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	id := func(x byte) byte { return x }
	for it := 0; it < 2000; it++ {
		a := randBytes(r, r.Intn(60), 1+r.Intn(30))
		b := randBytes(r, r.Intn(60), 1+r.Intn(30))
		s, err := Patience(a, b, id, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := Verify(s.Ops, a, b, eqb); err != nil {
			t.Fatalf("Patience(%q,%q): %v", a, b, err)
		}
		if !slices.Equal(Apply(s.Ops, a, b), b) {
			t.Fatal("Apply != b")
		}
		if min := int64(len(a) + len(b) - 2*lcsLen(a, b)); s.Cost < min || (s.Exact && s.Cost != min) {
			t.Fatalf("cost %d exact %v, minimum %d", s.Cost, s.Exact, min)
		}
	}
}

func TestPatienceAnchors(t *testing.T) {
	// Lines: unique anchors "X","Y"; repeated "}" must not be matched across them.
	a := []string{"p", "X", "q", "Y", "r"}
	b := []string{"P", "X", "Q", "Y", "R"}
	s, err := Patience(a, b, func(s string) string { return s }, nil)
	if err != nil || s.Cost != 6 || s.Exact {
		t.Fatalf("cost %d exact %v err %v", s.Cost, s.Exact, err)
	}
	// No anchor at all: pure Myers, exact.
	s, err = Patience([]byte("aabb"), []byte("bbaa"), func(x byte) byte { return x }, nil)
	if err != nil || !s.Exact {
		t.Fatalf("exact %v err %v", s.Exact, err)
	}
	// Limit propagates from the fallback.
	_, err = Patience([]byte("aaaaaaaaaa"), []byte("bbbbbbbbbb"), func(x byte) byte { return x }, &Options{MaxD: 2})
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckLenRealLimit(t *testing.T) {
	for _, c := range []struct {
		a, b int
		bad  bool
	}{
		{maxLen, 0, false}, {0, maxLen, false}, {maxLen + 1, 0, true},
		{0, maxLen + 1, true}, {maxLen, 1, true}, {1, maxLen, true},
		{maxLen, maxLen, true},
	} {
		if err := checkLen(c.a, c.b); (err != nil) != c.bad {
			t.Errorf("checkLen(%d,%d) = %v", c.a, c.b, err)
		}
	}
}

// lowerLimit makes the length limit small enough to exceed in a test.
func lowerLimit(t *testing.T, n int) {
	old := lenLimit
	lenLimit = n
	t.Cleanup(func() { lenLimit = old })
}

func TestTooLargeEntryPoints(t *testing.T) {
	lowerLimit(t, 10)
	mk := func(n int) []int { return make([]int, n) }
	eq := func(x, y int) bool { return x == y }
	key := func(x int) int { return x }
	for _, c := range []struct {
		a, b int
		bad  bool
	}{{11, 0, true}, {0, 11, true}, {6, 6, true}, {10, 0, false}, {5, 5, false}} {
		a, b := mk(c.a), mk(c.b)
		_, e1 := Myers(a, b, eq, nil)
		_, e2 := Patience(a, b, key, nil)
		_, e3 := Align(a, b, Costs[int]{Sub: func(x, y int) int { return 0 }}, nil)
		for name, err := range map[string]error{"Myers": e1, "Patience": e2, "Align": e3} {
			if errors.Is(err, ErrTooLarge) != c.bad {
				t.Errorf("%s(%d,%d) = %v, refusal want %v", name, c.a, c.b, err, c.bad)
			}
		}
	}
}

func TestVerifyBounds(t *testing.T) {
	one, none := []int{1}, []int{}
	for _, c := range []struct {
		name string
		ops  []Op
		a, b []int
		bad  bool
	}{
		{"equal past a", []Op{{Equal, 0, 0}}, none, one, true},
		{"equal past b", []Op{{Equal, 0, 0}}, one, none, true},
		{"substitute past a", []Op{{Substitute, 0, 0}}, none, one, true},
		{"delete past a", []Op{{Delete, 0, -1}}, none, none, true},
		{"insert past b", []Op{{Insert, -1, 0}}, none, none, true},
		{"insert into empty a", []Op{{Insert, -1, 0}}, none, one, false},
		{"delete to empty b", []Op{{Delete, 0, -1}}, one, none, false},
		{"delete wrong a", []Op{{Delete, 1, -1}, {Delete, 1, -1}}, []int{1, 2}, none, true},
		{"delete wrong b", []Op{{Delete, 0, 0}}, one, none, true},
		{"insert wrong a", []Op{{Insert, 0, 0}}, none, one, true},
		{"insert wrong b", []Op{{Insert, -1, 1}, {Insert, -1, 1}}, none, []int{1, 2}, true},
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: panic %v", c.name, r)
				}
			}()
			err := Verify(c.ops, c.a, c.b, func(x, y int) bool { return x == y })
			if (err != nil) != c.bad || (err != nil && !errors.Is(err, ErrInvalid)) {
				t.Errorf("%s: err = %v, want invalid=%v", c.name, err, c.bad)
			}
		}()
	}
}

// After a negative cost the aligner stops calling Sub: exactly one pass of
// the table (3x3) or of the first Hirschberg split (n*m) and nothing more.
func TestAlignStopsAfterBadCost(t *testing.T) {
	for _, n := range []int{3, 100} {
		calls := 0
		a, b := make([]int, n), make([]int, n)
		_, err := Align(a, b, Costs[int]{Sub: func(x, y int) int { calls++; return -1 }}, nil)
		if !errors.Is(err, ErrCost) {
			t.Fatalf("n=%d: err = %v", n, err)
		}
		if calls != n*n {
			t.Errorf("n=%d: Sub called %d times, want %d", n, calls, n*n)
		}
	}
}

func TestPatienceInternals(t *testing.T) {
	ints := func(a, b []int) *patience[int] {
		return &patience[int]{m: newMyers(a, b, func(x, y int) bool { return x == y }, nil)}
	}
	// A recorded error stops all work.
	p := ints([]int{1, 2, 3}, []int{4, 5, 6})
	p.m.err = ErrLimit
	p.rec(0, 3, 0, 3, 0)
	if len(p.m.ops) != 0 || p.anchored {
		t.Errorf("work after error: %d ops, anchored=%v", len(p.m.ops), p.anchored)
	}
	// anchors: nil without unique pairs, the chain otherwise.
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("anchors without candidates panicked: %v", r)
			}
		}()
		if got := ints([]int{1, 1, 2, 2}, []int{2, 2, 1, 1}).anchors(0, 4, 0, 4); got != nil {
			t.Errorf("anchors = %v, want nil", got)
		}
	}()
	if got := ints([]int{7, 1, 1}, []int{1, 1, 7}).anchors(0, 3, 0, 3); len(got) != 1 || got[0].ai != 0 || got[0].bj != 2 {
		t.Errorf("anchors = %v", got)
	}
	// An empty b-range is a plain delete: no allocation once ops has room.
	a := []int{1, 2, 3, 4, 5, 6, 7, 8}
	p = ints(a, nil)
	p.m.ops = make([]Op, 0, 8)
	if n := testing.AllocsPerRun(20, func() {
		p.m.ops = p.m.ops[:0]
		p.rec(0, len(a), 0, 0, 0)
	}); n != 0 {
		t.Errorf("empty b-range allocated %v times", n)
	}
	if len(p.m.ops) != 8 || p.m.ops[7] != (Op{Delete, 7, -1}) {
		t.Errorf("ops = %v", p.m.ops)
	}
}

func TestPatienceTwoGapsLimit(t *testing.T) {
	a := []int{-1, 1, 1, 1, 1, 1, 1, 100, 2, 2, 2, 2, 2, 2, 200, -2}
	b := []int{-3, 3, 3, 3, 3, 3, 3, 100, 4, 4, 4, 4, 4, 4, 200, -4}
	_, err := Patience(a, b, func(x int) int { return x }, &Options{MaxD: 2})
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v", err)
	}
}

func TestPatienceDeep(t *testing.T) {
	// A chain that yields one anchor per level exceeds the depth bound.
	n := 3 * maxPatienceDepth
	a := make([]int, 0, 2*n)
	b := make([]int, 0, 2*n)
	for i := 0; i < n; i++ {
		a = append(a, i, -1)
		b = append(b, i, -2)
	}
	s, err := Patience(a, b, func(x int) int { return x }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(s.Ops, a, b, func(x, y int) bool { return x == y }); err != nil {
		t.Fatal(err)
	}
}

func lev(a, b []byte) Costs[byte] {
	return Costs[byte]{Sub: func(x, y byte) int {
		if x == y {
			return 0
		}
		return 1
	}}
}

func TestAlignLevenshtein(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	for it := 0; it < 1500; it++ {
		n := r.Intn(120)
		if it%50 == 0 {
			n = 200 + r.Intn(200) // exercises the Hirschberg split
		}
		a := randBytes(r, n, 1+r.Intn(6))
		b := randBytes(r, r.Intn(n+10), 1+r.Intn(6))
		s, err := Align(a, b, lev(a, b), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := Verify(s.Ops, a, b, nil); err != nil {
			t.Fatal(err)
		}
		if want := int64(levenshtein.Distance(a, b)); s.Cost != want {
			t.Fatalf("Align cost %d, levenshtein %d (%q,%q)", s.Cost, want, a, b)
		}
		for _, op := range s.Ops {
			if op.Kind == Equal && a[op.A] != b[op.B] {
				t.Fatal("bad Equal")
			}
		}
	}
}

// refAlign is the plain O(NM) Needleman-Wunsch score with weighted gaps.
func refAlign(a, b []byte, sub func(x, y byte) int, del, ins func(byte) int) int64 {
	t := make([][]int64, len(a)+1)
	for i := range t {
		t[i] = make([]int64, len(b)+1)
	}
	for i := 1; i <= len(a); i++ {
		t[i][0] = t[i-1][0] + int64(del(a[i-1]))
	}
	for j := 1; j <= len(b); j++ {
		t[0][j] = t[0][j-1] + int64(ins(b[j-1]))
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			t[i][j] = min(t[i-1][j-1]+int64(sub(a[i-1], b[j-1])),
				t[i-1][j]+int64(del(a[i-1])), t[i][j-1]+int64(ins(b[j-1])))
		}
	}
	return t[len(a)][len(b)]
}

func TestAlignWeighted(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	sub := func(x, y byte) int {
		switch {
		case x == y:
			return 0
		case x|0x20 == y|0x20 || x+1 == y || y+1 == x:
			return 1
		}
		return 5
	}
	del := func(x byte) int { return 2 + int(x&1) }
	ins := func(y byte) int { return 3 }
	c := Costs[byte]{Sub: sub, Del: del, Ins: ins}
	for it := 0; it < 600; it++ {
		n := r.Intn(100)
		if it%30 == 0 {
			n = 150 + r.Intn(150)
		}
		a := randBytes(r, n, 8)
		b := randBytes(r, r.Intn(n+5), 8)
		s, err := Align(a, b, c, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := Verify(s.Ops, a, b, nil); err != nil {
			t.Fatal(err)
		}
		if want := refAlign(a, b, sub, del, ins); s.Cost != want {
			t.Fatalf("cost %d, want %d", s.Cost, want)
		}
	}
}

func TestAlignErrors(t *testing.T) {
	a, b := []byte("ab"), []byte("ba")
	bad := []Costs[byte]{
		{Sub: func(x, y byte) int { return -1 }},
		{Sub: func(x, y byte) int { return maxCost + 1 }},
		{Sub: lev(a, b).Sub, Del: func(byte) int { return -1 }},
		{Sub: lev(a, b).Sub, Ins: func(byte) int { return maxCost + 1 }},
	}
	for i, c := range bad {
		if _, err := Align(a, b, c, nil); !errors.Is(err, ErrCost) {
			t.Errorf("case %d: err = %v, want ErrCost", i, err)
		}
	}
	// Cost error found deep inside the split, and inside a table.
	big := randBytes(rand.New(rand.NewSource(6)), 300, 4)
	calls := 0
	c := Costs[byte]{Sub: func(x, y byte) int {
		calls++
		if calls > 5000 {
			return -1
		}
		return 1
	}}
	if _, err := Align(big, big, c, nil); !errors.Is(err, ErrCost) {
		t.Errorf("deep: err = %v", err)
	}
	if _, err := Align(big, big, lev(big, big), &Options{MaxCells: 100}); !errors.Is(err, ErrLimit) {
		t.Errorf("MaxCells: err = %v", err)
	}
	s, err := Align(a, b, Costs[byte]{Sub: lev(a, b).Sub}, &Options{MaxCells: 9})
	if err != nil || s.Cost != 2 {
		t.Errorf("cost %d err %v", s.Cost, err)
	}
}

func TestVerifyRejects(t *testing.T) {
	a, b := []byte("ab"), []byte("ab")
	bads := [][]Op{
		{{Equal, 0, 0}},                               // short
		{{Equal, 1, 0}, {Equal, 0, 1}},                // wrong index
		{{Delete, 0, 0}, {Insert, -1, 0}},             // delete with B
		{{Insert, 0, 0}},                              // insert with A
		{{Kind(9), 0, 0}},                             // bad kind
		{{Equal, 0, 0}, {Equal, 1, 1}, {Equal, 2, 2}}, // past the end
		{{Delete, 0, -1}, {Delete, 1, -1}},            // b uncovered
		{{Substitute, 0, 1}, {Equal, 1, 1}},           // wrong B
		{{Insert, -1, 0}, {Insert, -1, 1}, {Delete, 0, -1}, {Delete, 1, -1}, {Delete, 2, -1}},
	}
	for i, ops := range bads {
		if err := Verify(ops, a, b, eqb); !errors.Is(err, ErrInvalid) {
			t.Errorf("case %d: err = %v", i, err)
		}
	}
	if err := Verify([]Op{{Equal, 0, 0}, {Equal, 1, 1}}, a, []byte("ac"), eqb); !errors.Is(err, ErrInvalid) {
		t.Errorf("unequal Equal accepted: %v", err)
	}
	if err := Verify([]Op{{Equal, 0, 0}, {Equal, 1, 1}}, a, []byte("ac"), nil); err != nil {
		t.Errorf("nil eq: %v", err)
	}
}

func TestKindString(t *testing.T) {
	for k, w := range map[Kind]string{Equal: "equal", Insert: "insert", Delete: "delete", Substitute: "substitute", Kind(7): "Kind(7)"} {
		if k.String() != w {
			t.Errorf("%d: %q", k, k.String())
		}
	}
}

func FuzzMyers(f *testing.F) {
	f.Add([]byte("kitten"), []byte("sitting"))
	f.Add([]byte(""), []byte("abc"))
	f.Add([]byte("abcabba"), []byte("cbabac"))
	f.Fuzz(func(t *testing.T, a, b []byte) {
		if len(a) > 300 || len(b) > 300 {
			return
		}
		s := checkMyers(t, a, b, nil)
		if want := int64(len(a) + len(b) - 2*lcsLen(a, b)); s.Cost != want {
			t.Fatalf("cost %d, want %d", s.Cost, want)
		}
		p, err := Patience(a, b, func(x byte) byte { return x }, nil)
		if err != nil || Verify(p.Ops, a, b, eqb) != nil || p.Cost < s.Cost {
			t.Fatalf("patience: %v cost %d vs %d", err, p.Cost, s.Cost)
		}
		al, err := Align(a, b, lev(a, b), nil)
		if err != nil || Verify(al.Ops, a, b, nil) != nil {
			t.Fatalf("align: %v", err)
		}
		if int(al.Cost) != levenshtein.Distance(a, b) {
			t.Fatalf("align %d != levenshtein %d", al.Cost, levenshtein.Distance(a, b))
		}
	})
}
