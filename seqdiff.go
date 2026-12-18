// Package seqdiff computes edit scripts between two sequences of any element
// type: which elements are kept, inserted, deleted or substituted.
//
// Three engines share one result type:
//
//   - [Myers]: minimal insert/delete script, O(ND) time and linear space
//     (E. W. Myers, "An O(ND) Difference Algorithm and Its Variations",
//     Algorithmica 1(2), 1986: greedy forward algorithm, Fig. 2, with the
//     middle-snake divide and conquer of section 4b, Lemma 3).
//   - [Patience]: anchors on elements that occur exactly once on each side,
//     keeps the longest increasing chain of them, and recurses between the
//     anchors; ranges without anchors fall back to [Myers].
//   - [Align]: weighted global alignment (Needleman and Wunsch, J. Mol.
//     Biol. 48, 1970) in linear space by Hirschberg's divide and conquer
//     (CACM 18(6), 1975), with caller-supplied substitution and gap costs.
//
// Equality is a caller function, so tolerance matching (glyph positions
// within an epsilon, say) works; it must be reflexive for the result to be
// meaningful, and for [Myers] it should be symmetric.
//
// # Bounds
//
// Inputs whose combined length exceeds 2^31-8 ([Align]: either length above
// 2^30-8) are refused with [ErrTooLarge], on every platform, so index and
// table-size arithmetic cannot overflow 32-bit ints; CI runs the tests with
// GOARCH=386 to witness it. [Options.MaxD] caps the Myers search, exactly:
// a script of cost above MaxD is never returned (worst case O(ND));
// [Options.MaxCells] caps the work of [Align] (O(NM) time).
package seqdiff

import (
	"errors"
	"fmt"
)

// Kind is the type of one edit operation.
type Kind uint8

const (
	// Equal keeps a[A], which matches b[B].
	Equal Kind = iota
	// Insert adds b[B]; Op.A is -1.
	Insert
	// Delete removes a[A]; Op.B is -1.
	Delete
	// Substitute replaces a[A] by b[B] (only produced by [Align]).
	Substitute
)

func (k Kind) String() string {
	switch k {
	case Equal:
		return "equal"
	case Insert:
		return "insert"
	case Delete:
		return "delete"
	case Substitute:
		return "substitute"
	}
	return fmt.Sprintf("Kind(%d)", uint8(k))
}

// Op is one step of an edit script. A indexes the first sequence and B the
// second; the one that does not apply is -1.
type Op struct {
	Kind Kind
	A, B int
}

// Script is an edit script turning a into b.
type Script struct {
	// Ops lists the operations in order. Concatenating the A indices of the
	// non-Insert ops gives 0..len(a)-1, and likewise B for non-Delete ops.
	Ops []Op
	// Cost is the number of Insert and Delete ops for [Myers] and
	// [Patience], and the total weighted cost for [Align].
	Cost int64
	// Exact reports that Cost is the proven minimum. It is false only when
	// [Options.Degrade] replaced a search that hit [Options.MaxD], or when
	// [Patience] anchored (anchoring does not preserve minimality).
	Exact bool
}

// Options bounds the work done. A nil *Options means no bound.
type Options struct {
	// MaxD caps the edit distance searched by the Myers engine (0 = no
	// cap): a pair whose distance D exceeds MaxD fails (or degrades), one
	// with D <= MaxD succeeds. The search runs at most ceil(MaxD/2) rounds
	// per side, so time is O((N+M)*MaxD).
	MaxD int
	// Degrade makes a search that exceeds MaxD return a valid but
	// non-minimal script (the undecided range is deleted then inserted,
	// Exact=false) instead of [ErrLimit].
	Degrade bool
	// MaxCells caps (N+1)*(M+1) for [Align] (0 = no cap).
	MaxCells int64
}

var (
	// ErrLimit means a bound in [Options] was exceeded.
	ErrLimit = errors.New("seqdiff: limit exceeded")
	// ErrTooLarge means len(a)+len(b) is beyond 2^31-8, or, for [Align],
	// that either length is beyond 2^30-8.
	ErrTooLarge = errors.New("seqdiff: input too large")
	// ErrCost means a cost function returned a value outside [0, 2^30].
	ErrCost = errors.New("seqdiff: cost out of range")
	// ErrInvalid is returned by [Verify] for a malformed script.
	ErrInvalid = errors.New("seqdiff: invalid script")
)

const (
	// maxLen keeps every index and every Myers table size (2*((N+M+1)/2+1)+3
	// ints, at most 2^31-3) inside a 32-bit int.
	maxLen = 1<<31 - 8
	// maxAlign keeps Align's 2*(M+1) table of the n == 1 case inside a
	// 32-bit int.
	maxAlign = 1<<30 - 8
	maxCost  = 1 << 30
)

// lenLimit and alignLimit are maxLen and maxAlign; variables only so tests
// can lower them to a size they can build (a mutated check then over-runs a
// tiny bound instead of hanging).
var (
	lenLimit   = maxLen
	alignLimit = maxAlign
)

func checkLen(a, b int) error {
	// a > lenLimit-b rather than a+b > lenLimit: the sum can wrap on 32-bit.
	if a > lenLimit || b > lenLimit || a > lenLimit-b {
		return ErrTooLarge
	}
	return nil
}

// Verify checks that ops is a well-formed script from a to b: indices are
// consecutive and complete, and every Equal op satisfies eq (eq may be nil
// to skip that check). It returns an error wrapping [ErrInvalid].
func Verify[T any](ops []Op, a, b []T, eq func(x, y T) bool) error {
	i, j := 0, 0
	for n, op := range ops {
		if i >= len(a) && op.Kind != Insert || j >= len(b) && op.Kind != Delete {
			return fmt.Errorf("%w: op %d runs past the input", ErrInvalid, n)
		}
		switch op.Kind {
		case Equal, Substitute:
			if op.A != i || op.B != j {
				return fmt.Errorf("%w: op %d %v at (%d,%d), want (%d,%d)", ErrInvalid, n, op.Kind, op.A, op.B, i, j)
			}
			if op.Kind == Equal && eq != nil && !eq(a[i], b[j]) {
				return fmt.Errorf("%w: op %d: a[%d] != b[%d]", ErrInvalid, n, i, j)
			}
			i++
			j++
		case Delete:
			if op.A != i || op.B != -1 {
				return fmt.Errorf("%w: op %d delete at (%d,%d), want (%d,-1)", ErrInvalid, n, op.A, op.B, i)
			}
			i++
		case Insert:
			if op.A != -1 || op.B != j {
				return fmt.Errorf("%w: op %d insert at (%d,%d), want (-1,%d)", ErrInvalid, n, op.A, op.B, j)
			}
			j++
		default:
			return fmt.Errorf("%w: op %d has kind %d", ErrInvalid, n, op.Kind)
		}
	}
	if i != len(a) || j != len(b) {
		return fmt.Errorf("%w: covers %d/%d and %d/%d", ErrInvalid, i, len(a), j, len(b))
	}
	return nil
}

// Apply replays ops on a, taking inserted and substituted elements from b,
// and returns the resulting sequence (which equals b for a valid script).
func Apply[T any](ops []Op, a, b []T) []T {
	out := make([]T, 0, len(b))
	for _, op := range ops {
		switch op.Kind {
		case Equal:
			out = append(out, a[op.A])
		case Insert, Substitute:
			out = append(out, b[op.B])
		}
	}
	return out
}
