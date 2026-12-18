package seqdiff

// Myers returns a minimal insert/delete script from a to b: the number of
// Insert plus Delete ops is the smallest possible (len(a)+len(b)-2*LCS).
// Memory is O(min(N+M, MaxD)) beyond the output (O(N+M) when MaxD is 0, the
// two diagonal tables are sized for the worst case up front); time is
// O((N+M)D), O(N+M+D^2) expected.
//
// eq reports whether elements x of a and y of b match.
func Myers[T any](a, b []T, eq func(x, y T) bool, o *Options) (Script, error) {
	if err := checkLen(len(a), len(b)); err != nil {
		return Script{}, err
	}
	m := newMyers(a, b, eq, o)
	m.rec(0, len(a), 0, len(b))
	if m.err != nil {
		return Script{}, m.err
	}
	return Script{Ops: m.ops, Cost: m.cost, Exact: !m.degraded}, nil
}

type myers[T any] struct {
	a, b     []T
	eq       func(x, y T) bool
	vf, vb   []int
	off      int
	dl       int // rounds cap per side
	maxD     int // exact cap on the distance, 0 = none
	degrade  bool
	degraded bool
	err      error
	ops      []Op
	cost     int64
	// ia and ib, when set (the keyed path), are the interned classes of a
	// and b: two elements match when their classes are equal, and eq is
	// not called.
	ia, ib []int32
}

// same reports whether a[i] matches b[j].
func (m *myers[T]) same(i, j int) bool {
	if m.ia != nil {
		return m.ia[i] == m.ib[j]
	}
	return m.eq(m.a[i], m.b[j])
}

// fsnake follows the diagonal forward from (a0+x, b0+y) while elements
// match, within n and mm elements, and returns the new x.
func (m *myers[T]) fsnake(a0, b0, x, y, n, mm int) int {
	if ia, ib := m.ia, m.ib; ia != nil {
		for x < n && y < mm && ia[a0+x] == ib[b0+y] {
			x++
			y++
		}
		return x
	}
	for x < n && y < mm && m.eq(m.a[a0+x], m.b[b0+y]) {
		x++
		y++
	}
	return x
}

// bsnake is fsnake read backward from a1 and b1.
func (m *myers[T]) bsnake(a1, b1, x, y, n, mm int) int {
	if ia, ib := m.ia, m.ib; ia != nil {
		for x < n && y < mm && ia[a1-1-x] == ib[b1-1-y] {
			x++
			y++
		}
		return x
	}
	for x < n && y < mm && m.eq(m.a[a1-1-x], m.b[b1-1-y]) {
		x++
		y++
	}
	return x
}

func newMyers[T any](a, b []T, eq func(x, y T) bool, o *Options) *myers[T] {
	m := &myers[T]{a: a, b: b, eq: eq, dl: (len(a)+len(b)+1)/2 + 1}
	if o != nil {
		m.degrade = o.Degrade
		if o.MaxD > 0 {
			m.maxD = o.MaxD
			// ceil(MaxD/2) without MaxD+1, which wraps for MaxInt.
			if dl := o.MaxD/2 + o.MaxD%2; dl < m.dl {
				m.dl = dl
			}
		}
	}
	m.off = m.dl + 1
	m.vf = make([]int, 2*m.dl+3)
	m.vb = make([]int, 2*m.dl+3)
	return m
}

func (m *myers[T]) equal(a0, b0, n int) {
	for i := 0; i < n; i++ {
		m.ops = append(m.ops, Op{Equal, a0 + i, b0 + i})
	}
}

func (m *myers[T]) del(a0, a1 int) {
	for i := a0; i < a1; i++ {
		m.ops = append(m.ops, Op{Delete, i, -1})
	}
	m.cost += int64(a1 - a0)
}

func (m *myers[T]) ins(b0, b1 int) {
	for j := b0; j < b1; j++ {
		m.ops = append(m.ops, Op{Insert, -1, j})
	}
	m.cost += int64(b1 - b0)
}

// rec emits the script for a[a0:a1] against b[b0:b1].
func (m *myers[T]) rec(a0, a1, b0, b1 int) {
	pre := 0
	for a0+pre < a1 && b0+pre < b1 && m.same(a0+pre, b0+pre) {
		pre++
	}
	m.equal(a0, b0, pre)
	a0 += pre
	b0 += pre
	suf := 0
	for a1-suf > a0 && b1-suf > b0 && m.same(a1-1-suf, b1-1-suf) {
		suf++
	}
	a1 -= suf
	b1 -= suf
	switch {
	case a0 == a1:
		if m.within(b1-b0) || m.over() {
			m.ins(b0, b1)
		}
	case b0 == b1:
		if m.within(a1-a0) || m.over() {
			m.del(a0, a1)
		}
	default:
		x, y, u, v, ok := m.middle(a0, a1, b0, b1)
		switch {
		case ok:
			m.rec(a0, x, b0, y)
			m.equal(x, y, u-x)
			m.rec(u, a1, v, b1)
		case m.over():
			m.del(a0, a1)
			m.ins(b0, b1)
		}
	}
	m.equal(a1, b1, suf)
}

// within reports whether a (sub)range of distance d still fits MaxD given the
// cost already emitted. The rounds cap alone rounds MaxD up to an even
// number; the emitted cost plus a sub-range's distance never exceeds the whole
// pair's, so checking every range is exact. The budget is shared by every
// range of one call ([Patience] gaps included).
func (m *myers[T]) within(d int) bool {
	return m.maxD == 0 || m.cost+int64(d) <= int64(m.maxD)
}

// over handles a range that does not fit MaxD. It reports whether the caller
// should emit the range anyway (Degrade), after marking the script inexact;
// otherwise it records ErrLimit.
func (m *myers[T]) over() bool {
	if m.degrade {
		m.degraded = true
		return true
	}
	m.err = ErrLimit
	return false
}

// middle finds the middle snake (x,y)-(u,v) of an optimal path through
// a[a0:a1] x b[b0:b1] (Myers 1986, section 4b). Coordinates returned are
// absolute. ok is false when the round cap is reached first.
func (m *myers[T]) middle(a0, a1, b0, b1 int) (x, y, u, v int, ok bool) {
	n, mm := a1-a0, b1-b0
	delta := n - mm
	odd := delta&1 != 0
	maxd := (n + mm + 1) / 2
	if m.dl < maxd {
		maxd = m.dl
	}
	vf, vb, off := m.vf, m.vb, m.off
	vf[off+1] = 0
	vb[off+1] = 0
	for d := 0; d <= maxd; d++ {
		for k := -d; k <= d; k += 2 {
			var px int
			if k == -d || (k != d && vf[off+k-1] < vf[off+k+1]) {
				px = vf[off+k+1]
			} else {
				px = vf[off+k-1] + 1
			}
			py := px - k
			cx := m.fsnake(a0, b0, px, py, n, mm)
			cy := cx - k
			vf[off+k] = cx
			if odd && k >= delta-(d-1) && k <= delta+(d-1) && cx+vb[off+delta-k] >= n {
				return a0 + px, b0 + py, a0 + cx, b0 + cy, m.within(2*d - 1)
			}
		}
		for k := -d; k <= d; k += 2 {
			var px int
			if k == -d || (k != d && vb[off+k-1] < vb[off+k+1]) {
				px = vb[off+k+1]
			} else {
				px = vb[off+k-1] + 1
			}
			py := px - k
			cx := m.bsnake(a1, b1, px, py, n, mm)
			cy := cx - k
			vb[off+k] = cx
			if kf := delta - k; !odd && kf >= -d && kf <= d && cx+vf[off+kf] >= n {
				return a1 - cx, b1 - cy, a1 - px, b1 - py, m.within(2 * d)
			}
		}
	}
	return 0, 0, 0, 0, false
}
