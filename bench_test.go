package seqdiff

import (
	"math/rand"
	"testing"
)

// benchPair builds n "lines" and a copy with about 1% of them replaced,
// inserted or deleted, the shape of a typical source-file diff.
func benchPair(n int) (a, b []int) {
	r := rand.New(rand.NewSource(1))
	a = make([]int, n)
	for i := range a {
		a[i] = i
	}
	b = make([]int, 0, n)
	next := n
	for _, v := range a {
		switch r.Intn(300) {
		case 0:
			b = append(b, next)
			next++
		case 1:
			// delete
		case 2:
			b = append(b, v, next)
			next++
		default:
			b = append(b, v)
		}
	}
	return a, b
}

func eqInt(x, y int) bool { return x == y }

func BenchmarkMyers100k(b *testing.B) {
	x, y := benchPair(100_000)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Myers(x, y, eqInt, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPatience100k(b *testing.B) {
	x, y := benchPair(100_000)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Patience(x, y, func(v int) int { return v }, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAlign2k(b *testing.B) {
	x, y := benchPair(2_000)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Align(x, y, Costs[int]{Sub: func(p, q int) int {
			if p == q {
				return 0
			}
			return 1
		}}, nil); err != nil {
			b.Fatal(err)
		}
	}
}
