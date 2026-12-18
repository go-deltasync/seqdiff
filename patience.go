package seqdiff

import "sort"

// maxPatienceDepth bounds the anchor recursion; below it, [Myers] finishes.
const maxPatienceDepth = 64

// Patience returns an anchored script from a to b. Elements are compared
// through key: two elements match when their keys are equal. Elements whose
// key occurs exactly once in each range are anchor candidates; the longest
// chain of candidates that is increasing in both sequences is kept as Equal
// ops, and the gaps between anchors are solved recursively (up to 64 levels)
// and then by [Myers]. Ranges with no anchor go to Myers at once.
//
// The script is valid but, unlike [Myers], not always minimal; Exact is
// therefore false whenever an anchor was used. On long inputs with many
// repeated elements anchoring avoids matching unrelated repeats, and the
// work is O(N log N) plus the Myers cost of the gaps. [Options.MaxD] is one
// budget for the whole call: the script returned costs at most MaxD, and the
// call succeeds whenever the pair's edit distance is at most MaxD (an anchored
// script that overshoots falls back to [Myers]).
func Patience[T any, K comparable](a, b []T, key func(T) K, o *Options) (Script, error) {
	if err := checkLen(len(a), len(b)); err != nil {
		return Script{}, err
	}
	ka := make([]K, len(a))
	for i := range a {
		ka[i] = key(a[i])
	}
	kb := make([]K, len(b))
	for i := range b {
		kb[i] = key(b[i])
	}
	m := newMyers(ka, kb, func(x, y K) bool { return x == y }, o)
	p := &patience[K]{m: m}
	p.rec(0, len(ka), 0, len(kb), 0)
	if p.anchored && (m.err != nil || m.degraded) {
		// The anchored script is not minimal, so it can overshoot MaxD (and
		// degrade later gaps) although the pair's distance fits: only Myers,
		// under the same budget, can decide.
		return Myers(ka, kb, m.eq, o)
	}
	if m.err != nil {
		return Script{}, m.err
	}
	return Script{Ops: m.ops, Cost: m.cost, Exact: !m.degraded && !p.anchored}, nil
}

type patience[K comparable] struct {
	m        *myers[K]
	anchored bool
}

type occ struct{ ai, bj, na, nb int }

func (p *patience[K]) rec(a0, a1, b0, b1, depth int) {
	m := p.m
	if m.err != nil {
		return
	}
	pre := 0
	for a0+pre < a1 && b0+pre < b1 && m.a[a0+pre] == m.b[b0+pre] {
		pre++
	}
	m.equal(a0, b0, pre)
	a0 += pre
	b0 += pre
	suf := 0
	for a1-suf > a0 && b1-suf > b0 && m.a[a1-1-suf] == m.b[b1-1-suf] {
		suf++
	}
	a1 -= suf
	b1 -= suf
	defer m.equal(a1, b1, suf)
	// An empty a-range needs no guard: it has no anchors and m.rec inserts.
	// An empty b-range is short-cut because anchors would index all of a.
	if b0 == b1 {
		if m.within(a1-a0) || m.over() {
			m.del(a0, a1)
		}
		return
	}
	var anchors []occ
	if depth < maxPatienceDepth {
		anchors = p.anchors(a0, a1, b0, b1)
	}
	if len(anchors) == 0 {
		m.rec(a0, a1, b0, b1)
		return
	}
	p.anchored = true
	ai, bj := a0, b0
	for _, an := range anchors {
		p.rec(ai, an.ai, bj, an.bj, depth+1)
		m.equal(an.ai, an.bj, 1)
		ai, bj = an.ai+1, an.bj+1
	}
	p.rec(ai, a1, bj, b1, depth+1)
}

// anchors returns the longest chain of keys unique in both ranges, ordered
// by position (patience sorting on the b positions).
func (p *patience[K]) anchors(a0, a1, b0, b1 int) []occ {
	m := p.m
	cnt := make(map[K]*occ, a1-a0)
	for i := a0; i < a1; i++ {
		if o, ok := cnt[m.a[i]]; ok {
			o.na++
		} else {
			cnt[m.a[i]] = &occ{ai: i, na: 1}
		}
	}
	for j := b0; j < b1; j++ {
		if o, ok := cnt[m.b[j]]; ok {
			o.nb++
			o.bj = j
		}
	}
	var cand []occ
	for i := a0; i < a1; i++ {
		if o := cnt[m.a[i]]; o != nil && o.na == 1 && o.nb == 1 && o.ai == i {
			cand = append(cand, *o)
		}
	}
	if len(cand) == 0 {
		return nil
	}
	// Longest increasing subsequence on bj: tails[l] = index in cand of the
	// smallest tail of an increasing chain of length l+1.
	tails := make([]int, 0, 16)
	prev := make([]int, len(cand))
	for c := range cand {
		l := sort.Search(len(tails), func(t int) bool { return cand[tails[t]].bj >= cand[c].bj })
		if l > 0 {
			prev[c] = tails[l-1]
		} else {
			prev[c] = -1
		}
		if l == len(tails) {
			tails = append(tails, c)
		} else {
			tails[l] = c
		}
	}
	out := make([]occ, len(tails))
	for c, l := tails[len(tails)-1], len(tails)-1; l >= 0; c, l = prev[c], l-1 {
		out[l] = cand[c]
	}
	return out
}
