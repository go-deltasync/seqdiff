# seqdiff

Edit scripts for any sequence, in pure Go (generic, Go 1.27). Where
`go-simd/levenshtein` returns a distance, seqdiff returns the script: a list of
`Equal`, `Insert`, `Delete` and `Substitute` operations with indices into both
inputs.

```bash
go get github.com/go-deltasync/seqdiff@v0.1.0
```

Documentation: <https://go-deltasync.github.io/docs/latest/seqdiff/>.

```go
s, err := seqdiff.Myers(a, b, func(x, y Glyph) bool { return x.Near(y, 0.01) }, nil)
for _, op := range s.Ops { fmt.Println(op.Kind, op.A, op.B) }
```

| Function | Algorithm | Result |
|---|---|---|
| `Myers` | Myers 1986 O(ND), linear-space middle snake (section 4b) | minimal insert/delete script, caller-supplied equality (tolerances allowed) |
| `Patience` | unique-key anchors (longest chain), Myers between anchors | fast on long sequences; not always minimal (`Script.Exact` says which) |
| `Align` | Needleman-Wunsch 1970 costs, Hirschberg 1975 linear space | minimal-cost global alignment with caller costs for substitution, insertion, deletion |
| `Verify`, `Apply` | | check a script against its inputs; replay it |

## Bounds

* `Options.MaxD` is exact: a pair whose edit distance D is at most `MaxD`
  succeeds, one with D > `MaxD` returns `ErrLimit`, or with `Options.Degrade`
  replaces the unresolved range by delete-then-insert (valid, not minimal,
  `Exact == false`). `MaxD == 0` means no cap.
* `Options.MaxCells` caps the work of `Align` (`ErrLimit`).
* `len(a)+len(b)` above 2^31-8 gives `ErrTooLarge`; `Align` also refuses either
  length above 2^30-8. Costs outside [0, 2^30] give `ErrCost`; totals are
  `int64`, so nothing wraps. CI runs the suite with `GOARCH=386` to witness it.
* Memory is O(N+M) (O(min(N+M, MaxD)) for `Myers` when `MaxD` is set);
  `Patience` recursion depth is capped at 64.

## Verification

Tests assert, against brute-force dynamic programming: Myers cost equals
the LCS distance, `Align` equals `levenshtein.Distance` on strings and a
reference Needleman-Wunsch for weighted costs, and `Apply(script, a)` yields
`b` for every script. `FuzzMyers` runs all three algorithms; its corpus is
in `testdata/fuzz`. Statement coverage is 100 % and CI refuses less.

## Benchmarks

`bench/` is its own module (line diffs vs GNU diffutils `diff`, sergi/go-diff,
hexops/gotextdiff; Go's `internal/diff` and `x/tools/internal/diff/lcs` are not
importable). Measured 2026-12-18 on one core of an AMD EPYC 7702 at load 1.7,
median of 5, milliseconds; full table, allocations and method in
`bench/RESULTS.txt`.

| case | Myers | Patience | GNU `--minimal` | Myers / GNU min |
|---|---|---|---|---|
| server.go 2 % edits | 0.62 | 1.58 | 1.45 | 0.43 |
| server.go 20 % edits | 6.88 | 1.69 | 3.66 | 1.88 |
| rewriteAMD64.go 1 % | 29.2 | 30.4 | 20.8 | 1.40 |
| random 4 symbols, 5k | 113.6 | 114.8 | 35.6 | 3.19 |
| unrelated 3k | 74.2 | 75.7 | 22.2 | 3.35 |

`Myers` is slower than GNU `--minimal` on four of five cases: an open defect,
tracked in issue #2. It is 1.6x-25x faster than gotextdiff.

## Why `go-deltasync`

The org already holds the diff and delta family (`rdiff`, `vcdiff`, `zsync2`,
`zchunk`, `bita`, `chunk`). `go-simd` is for SIMD kernels and `go-typeset` for
typesetting; neither fits a generic sequence algorithm. First consumer:
go-tex, for glyph, line and trace diffs of its PDFs against pdflatex's.

## References

E. W. Myers, "An O(ND) Difference Algorithm and Its Variations",
Algorithmica 1(2), 1986 (read). D. S. Hirschberg, CACM 18(6), 1975, and
S. B. Needleman, C. D. Wunsch, J. Mol. Biol. 48, 1970 (cited, not re-read).
