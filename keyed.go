package seqdiff

// MyersKeyed is [Myers] for elements that can be compared through a key: two
// elements match when their keys are equal. It returns the same minimal
// script cost as Myers called with key equality, faster, because
//
//   - keys are interned to integer classes once, so the search compares two
//     int32 values instead of calling a function, and
//   - elements whose key occurs on one side only can never be Equal, so they
//     are removed before the search (it then runs on the remaining elements)
//     and put back as Delete or Insert ops afterwards. This is the part of
//     GNU diff's discard_confusing_lines that is exact: it keeps the script
//     minimal, unlike the same function's discarding of frequent lines, or
//     its TOO_EXPENSIVE cut-off, which this library does not do.
//
// [Options.MaxD] bounds the whole script, discarded elements included; when
// the discarded elements alone reach MaxD, nothing is discarded, so the
// bound applies exactly as for [Myers].
func MyersKeyed[T any, K comparable](a, b []T, key func(T) K, o *Options) (Script, error) {
	if err := checkLen(len(a), len(b)); err != nil {
		return Script{}, err
	}
	ids := make(map[K]int32)
	var seen []uint8 // per class: bit 1 occurs in a, bit 2 occurs in b
	intern := func(s []T, bit uint8) []int32 {
		out := make([]int32, len(s))
		for i := range s {
			k := key(s[i])
			id, ok := ids[k]
			if !ok {
				id = int32(len(seen))
				ids[k] = id
				seen = append(seen, 0)
			}
			seen[id] |= bit
			out[i] = id
		}
		return out
	}
	ia, ib := intern(a, 1), intern(b, 2)

	keepA := make([]int, 0, len(ia))
	ra := make([]int32, 0, len(ia))
	for i, id := range ia {
		if seen[id] == 3 {
			keepA = append(keepA, i)
			ra = append(ra, id)
		}
	}
	keepB := make([]int, 0, len(ib))
	rb := make([]int32, 0, len(ib))
	for j, id := range ib {
		if seen[id] == 3 {
			keepB = append(keepB, j)
			rb = append(rb, id)
		}
	}
	disc := len(ia) - len(ra) + len(ib) - len(rb)
	oo := Options{}
	if o != nil {
		oo = *o
	}
	if oo.MaxD > 0 && disc >= oo.MaxD {
		// The budget cannot absorb the discards: search the whole input.
		ra, rb, keepA, keepB, disc = ia, ib, nil, nil, 0
	}
	if oo.MaxD > 0 {
		oo.MaxD -= disc
	}
	m := newMyers(ra, rb, nil, &oo)
	m.ia, m.ib = ra, rb
	m.rec(0, len(ra), 0, len(rb))
	if m.err != nil {
		return Script{}, m.err
	}
	if disc == 0 {
		return Script{Ops: m.ops, Cost: m.cost, Exact: !m.degraded}, nil
	}
	// Put the discarded elements back: every pending Delete or Insert is
	// flushed just before the next op that reaches past it.
	out := make([]Op, 0, len(m.ops)+disc)
	pa, pb := 0, 0
	for _, op := range m.ops {
		switch op.Kind {
		case Equal:
			i, j := keepA[op.A], keepB[op.B]
			for ; pa < i; pa++ {
				out = append(out, Op{Delete, pa, -1})
			}
			for ; pb < j; pb++ {
				out = append(out, Op{Insert, -1, pb})
			}
			out = append(out, Op{Equal, i, j})
			pa, pb = i+1, j+1
		case Delete:
			for i := keepA[op.A]; pa <= i; pa++ {
				out = append(out, Op{Delete, pa, -1})
			}
		default: // Insert
			for j := keepB[op.B]; pb <= j; pb++ {
				out = append(out, Op{Insert, -1, pb})
			}
		}
	}
	for ; pa < len(ia); pa++ {
		out = append(out, Op{Delete, pa, -1})
	}
	for ; pb < len(ib); pb++ {
		out = append(out, Op{Insert, -1, pb})
	}
	return Script{Ops: out, Cost: m.cost + int64(disc), Exact: !m.degraded}, nil
}
