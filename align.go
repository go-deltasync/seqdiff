package seqdiff

// Costs defines a weighted alignment. All costs are non-negative and at
// most 2^30; a larger or negative value makes [Align] return [ErrCost].
type Costs[T any] struct {
	// Sub is the cost of aligning x (from a) with y (from b); 0 means a
	// match and yields an Equal op. Required.
	Sub func(x, y T) int
	// Del is the cost of deleting x from a. Nil means 1.
	Del func(x T) int
	// Ins is the cost of inserting y from b. Nil means 1.
	Ins func(y T) int
}

// Align returns a minimum-cost global alignment of a and b (Needleman and
// Wunsch 1970), computed in O(N+M) memory by Hirschberg's divide and
// conquer (1975) and O(N*M) time. Among equal-cost alignments the choice is
// deterministic but unspecified. Set [Options.MaxCells] to refuse inputs
// whose (N+1)*(M+1) exceeds it.
func Align[T any](a, b []T, c Costs[T], o *Options) (Script, error) {
	if err := checkLen(len(a), len(b)); err != nil {
		return Script{}, err
	}
	if len(a) > alignLimit || len(b) > alignLimit {
		return Script{}, ErrTooLarge
	}
	if o != nil && o.MaxCells > 0 && (int64(len(a))+1)*(int64(len(b))+1) > o.MaxCells {
		return Script{}, ErrLimit
	}
	al := &aligner[T]{a: a, b: b, sub: c.Sub}
	al.del = make([]int64, len(a))
	for i := range a {
		v := 1
		if c.Del != nil {
			v = c.Del(a[i])
		}
		if v < 0 || v > maxCost {
			return Script{}, ErrCost
		}
		al.del[i] = int64(v)
	}
	al.ins = make([]int64, len(b))
	for j := range b {
		v := 1
		if c.Ins != nil {
			v = c.Ins(b[j])
		}
		if v < 0 || v > maxCost {
			return Script{}, ErrCost
		}
		al.ins[j] = int64(v)
	}
	w := len(b) + 1
	al.f = make([]int64, w)
	al.r = make([]int64, w)
	al.rec(0, len(a), 0, len(b))
	if al.bad {
		return Script{}, ErrCost
	}
	return Script{Ops: al.ops, Cost: al.cost, Exact: true}, nil
}

type aligner[T any] struct {
	a, b     []T
	sub      func(x, y T) int
	del, ins []int64
	f, r     []int64
	tab      []int64
	ops      []Op
	cost     int64
	bad      bool
}

func (al *aligner[T]) s(i, j int) int64 {
	v := al.sub(al.a[i], al.b[j])
	if v < 0 || v > maxCost {
		al.bad = true
		return maxCost
	}
	return int64(v)
}

func (al *aligner[T]) rec(a0, a1, b0, b1 int) {
	if al.bad {
		return
	}
	n, m := a1-a0, b1-b0
	switch {
	case n == 0:
		for j := b0; j < b1; j++ {
			al.ops = append(al.ops, Op{Insert, -1, j})
			al.cost += al.ins[j]
		}
		return
	case m == 0:
		for i := a0; i < a1; i++ {
			al.ops = append(al.ops, Op{Delete, i, -1})
			al.cost += al.del[i]
		}
		return
	case n == 1 || smallTable(n, m):
		al.table(a0, a1, b0, b1)
		return
	}
	mid := a0 + n/2
	al.fwd(a0, mid, b0, b1)
	al.rev(mid, a1, b0, b1)
	best, bj := int64(-1), 0
	for j := 0; j <= m; j++ {
		if t := al.f[j] + al.r[j]; best < 0 || t < best {
			best, bj = t, j
		}
	}
	al.rec(a0, mid, b0, b0+bj)
	al.rec(mid, a1, b0+bj, b1)
}

// smallTable reports whether (n+1)*(m+1) <= 4096, without the product, which
// wraps a 32-bit int (n = m = 65535 gives 0): n+1 <= floor(4096/(m+1)).
func smallTable(n, m int) bool { return n+1 <= 4096/(m+1) }

// fwd sets f[j] to the cost of aligning a[a0:a1] with b[b0:b0+j].
func (al *aligner[T]) fwd(a0, a1, b0, b1 int) {
	f := al.f
	m := b1 - b0
	f[0] = 0
	for j := 1; j <= m; j++ {
		f[j] = f[j-1] + al.ins[b0+j-1]
	}
	for i := a0; i < a1; i++ {
		d := al.del[i]
		diag := f[0]
		f[0] += d
		for j := 1; j <= m; j++ {
			up := f[j]
			v := diag + al.s(i, b0+j-1)
			if w := up + d; w < v {
				v = w
			}
			if w := f[j-1] + al.ins[b0+j-1]; w < v {
				v = w
			}
			f[j] = v
			diag = up
		}
	}
}

// rev sets r[j] to the cost of aligning a[a0:a1] with b[b0+j:b1].
func (al *aligner[T]) rev(a0, a1, b0, b1 int) {
	r := al.r
	m := b1 - b0
	r[m] = 0
	for j := m - 1; j >= 0; j-- {
		r[j] = r[j+1] + al.ins[b0+j]
	}
	for i := a1 - 1; i >= a0; i-- {
		d := al.del[i]
		diag := r[m]
		r[m] += d
		for j := m - 1; j >= 0; j-- {
			down := r[j]
			v := diag + al.s(i, b0+j)
			if w := down + d; w < v {
				v = w
			}
			if w := r[j+1] + al.ins[b0+j]; w < v {
				v = w
			}
			r[j] = v
			diag = down
		}
	}
}

// table solves a small rectangle with the full matrix and a traceback.
func (al *aligner[T]) table(a0, a1, b0, b1 int) {
	n, m := a1-a0, b1-b0
	w := m + 1
	if need := (n + 1) * w; cap(al.tab) < need {
		al.tab = make([]int64, need)
	}
	t := al.tab[:(n+1)*w]
	t[0] = 0
	for j := 1; j <= m; j++ {
		t[j] = t[j-1] + al.ins[b0+j-1]
	}
	for i := 1; i <= n; i++ {
		d := al.del[a0+i-1]
		t[i*w] = t[(i-1)*w] + d
		for j := 1; j <= m; j++ {
			v := t[(i-1)*w+j-1] + al.s(a0+i-1, b0+j-1)
			if x := t[(i-1)*w+j] + d; x < v {
				v = x
			}
			if x := t[i*w+j-1] + al.ins[b0+j-1]; x < v {
				v = x
			}
			t[i*w+j] = v
		}
	}
	if al.bad {
		return
	}
	// Trace back from (n,m), collecting ops in reverse.
	start := len(al.ops)
	i, j := n, m
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && t[i*w+j] == t[(i-1)*w+j-1]+al.s(a0+i-1, b0+j-1):
			k := Substitute
			sc := al.s(a0+i-1, b0+j-1)
			if sc == 0 {
				k = Equal
			}
			al.ops = append(al.ops, Op{k, a0 + i - 1, b0 + j - 1})
			al.cost += sc
			i--
			j--
		case i > 0 && t[i*w+j] == t[(i-1)*w+j]+al.del[a0+i-1]:
			al.ops = append(al.ops, Op{Delete, a0 + i - 1, -1})
			al.cost += al.del[a0+i-1]
			i--
		default:
			al.ops = append(al.ops, Op{Insert, -1, b0 + j - 1})
			al.cost += al.ins[b0+j-1]
			j--
		}
	}
	seg := al.ops[start:]
	for l, r := 0, len(seg)-1; l < r; l, r = l+1, r-1 {
		seg[l], seg[r] = seg[r], seg[l]
	}
}
